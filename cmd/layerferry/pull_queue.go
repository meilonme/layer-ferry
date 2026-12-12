package main

import (
	"context"
	"errors"
	"fmt"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"layerferry/internal/store"
	"layerferry/internal/task"
	"strings"
	"time"
)

type pullRequest struct {
	Config                                database.Registry
	Repo, Tag, Platform, LocalRef, Digest string
	Mounted                               bool
}

func (m *model) submitBrowserPull(b *browser) {
	req := pullRequest{Config: database.Registry{Address: b.address, CAFile: b.caFile, TrustedOrigins: b.trustedOrigins}, Repo: strings.TrimSpace(b.repo), Tag: strings.TrimSpace(b.tag), Platform: "all", LocalRef: b.selectedPath, Digest: b.detail.Digest, Mounted: b.mounted}
	if !b.canPull() {
		b.result = "请先选择镜像及 Tag，并等待详情加载完成"
		return
	}
	if b.mounted {
		found := false
		for _, r := range m.registries {
			if r.Address == b.address {
				req.Config = r
				found = true
				break
			}
		}
		if !found {
			b.result = "仓库配置已移除"
			return
		}
	}
	cred := registry.Credentials{Username: b.username, Password: b.password.Text()}
	if req.Mounted {
		cred = registry.Credentials{}
	} // reload system credentials at execution
	id, err := m.enqueuePull(req, cred)
	if err != nil {
		b.result = err.Error()
		return
	}
	b.result = fmt.Sprintf("已加入拉取队列 #%d，可在任务中心查看进度", id)
}
func (m *model) enqueuePull(req pullRequest, temporary registry.Credentials) (uint64, error) {
	if req.Mounted {
		found := false
		for _, r := range m.registries {
			if r == req.Config {
				found = true
				break
			}
		}
		if !found {
			return 0, errors.New("仓库配置已改变，请重新提交拉取")
		}
	}
	id, ctx, ready, err := m.tasks.Enqueue(context.Background(), "pull", req.Repo+":"+req.Tag, task.LaneCAS)
	if err != nil {
		return 0, err
	}
	go func() {
		var message string
		var list []v1.Descriptor
		var listOK bool
		var transferred, cached int64
		err := task.WaitTurn(ctx, ready)
		if err == nil {
			var client *registry.Client
			if req.Mounted {
				client, _, err = syncClient(req.Config, false)
			} else {
				client, err = registry.NewClientWithOptions(req.Config.Address, temporary, registry.ClientOptions{CAFile: req.Config.CAFile, TrustedOrigins: req.Config.TrustedOrigins})
			}
			if err == nil {
				var src *registry.ImageSource
				src, err = client.ImageSource(req.Repo)
				if err == nil {
					if req.LocalRef == "" {
						req.LocalRef = src.Reference(req.Tag)
					}
					if req.Digest == "" {
						var d v1.Descriptor
						d, _, err = src.Manifest(ctx, req.Tag)
						if err == nil {
							req.Digest = d.Digest.String()
						}
					}
					if err == nil {
						last := time.Now()
						var previous int64
						var d v1.Descriptor
						d, err = m.images.Pull(ctx, src, req.Digest, req.LocalRef, req.Platform, func(p store.Progress) {
							if p.Manifest {
								return
							}
							if p.Cached {
								cached += p.Bytes
							} else {
								transferred += p.Bytes
							}
							now := time.Now()
							elapsed := now.Sub(last)
							if elapsed < 200*time.Millisecond {
								return
							}
							speed := float64(transferred-previous) / elapsed.Seconds() / (1 << 20)
							last, previous = now, transferred
							m.tasks.Progress(id, transferred, cached, speed)
							m.invalidator.Invalidate()
						})
						if err == nil {
							message = fmt.Sprintf("已保存 %s · %s", req.LocalRef, d.Digest)
							list, err = m.images.List()
							listOK = err == nil
						}
					}
				}
			}
		}
		if err != nil {
			message = err.Error()
		}
		m.tasks.Progress(id, transferred, cached, 0)
		retryable := req.Digest != "" && (req.Mounted || (temporary.Username == "" && temporary.Password == "")) && err != nil
		// The request retained for manual retry has no password or token.
		m.invalidator.Post(func() {
			m.localStatus = message
			if listOK {
				m.localItems = list
			}
			if retryable {
				if m.pullRetries == nil {
					m.pullRetries = map[uint64]pullRequest{}
				}
				m.pullRetries[id] = req
				valid := map[uint64]bool{}
				for _, r := range m.tasks.Snapshot() {
					valid[r.ID] = true
				}
				for old := range m.pullRetries {
					if !valid[old] {
						delete(m.pullRetries, old)
					}
				}
			}
		})
		m.tasks.Finish(id, err, message)
		m.invalidator.Invalidate()
	}()
	return id, nil
}
func (m *model) retryPull(id uint64) {
	req, ok := m.pullRetries[id]
	if !ok {
		return
	}
	next, err := m.enqueuePull(req, registry.Credentials{})
	if err != nil {
		m.status = err.Error()
		return
	}
	delete(m.pullRetries, id)
	m.status = fmt.Sprintf("已加入重试任务 #%d（固定源 Digest）", next)
}
