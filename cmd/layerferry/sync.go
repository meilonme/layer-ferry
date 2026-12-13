package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/credential"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"layerferry/internal/syncer"
	"layerferry/internal/task"
)

type syncPage struct {
	source, target                      database.Registry
	selection                           string
	selectionResize                     syncSelectionResize
	mappings                            []*prefixRow
	nextMappingID                       uint64
	profileName, profileChoice          string
	saveAsOpen, previewOpen, resultOpen bool
	saveAsName, saveAsStatus            string
	policy                              syncer.Policy
	mode                                syncer.Mode
	sourceSaved, targetSaved            bool
	authInitialized                     bool
	profiles                            []database.SyncProfile
	profilesLoaded                      bool
	plan                                *syncer.Plan
	planSource, planTarget              database.Registry
	planSrcAnon, planDstAnon            bool
	results                             []syncer.Result
	status                              string
	taskID                              uint64
	retrying                            bool
}

func (s *syncPage) config() syncer.Config {
	policy, mode := s.policy, s.mode
	if policy == "" {
		policy = syncer.Report
	}
	if mode == "" {
		mode = syncer.Direct
	}
	var rules []syncer.PrefixMapping
	for _, r := range s.mappings {
		rule := syncer.PrefixMapping{Source: strings.TrimSpace(r.Source), Target: strings.TrimSpace(r.Target)}
		if rule.Source != "" || rule.Target != "" {
			rules = append(rules, rule)
		}
	}
	return syncer.Config{SourceAddress: s.source.Address, TargetAddress: s.target.Address, Selection: s.selection, PrefixMappings: rules, Policy: policy, Mode: mode}
}
func (s *syncPage) current(m *model) bool {
	source, target := false, false
	for _, r := range m.registries {
		if r == s.source {
			source = true
		}
		if r == s.target {
			target = true
		}
	}
	return source && target && s.source.ID != 0 && s.target.ID != 0
}
func (s *syncPage) validPlan(m *model) bool {
	return s.current(m) && s.plan != nil && s.plan.Config.Equal(s.config()) && s.planSource == s.source && s.planTarget == s.target && s.planSrcAnon == !s.sourceSaved && s.planDstAnon == !s.targetSaved
}
func syncClient(r database.Registry, anonymous bool) (*registry.Client, registry.Credentials, error) {
	creds := registry.Credentials{}
	if !anonymous && strings.HasPrefix(r.Address, "https://") {
		var err error
		creds, err = credential.Load(r.Address)
		if err != nil && !errors.Is(err, app.ErrSecretNotFound) {
			return nil, creds, err
		}
	}
	c, err := registry.NewClientWithOptions(r.Address, creds, registry.ClientOptions{CAFile: r.CAFile, TrustedOrigins: r.TrustedOrigins})
	return c, creds, err
}
func (s *syncPage) run(m *model, execute bool) {
	if m.localBusy || m.browser.busy {
		return
	}
	if !s.current(m) {
		s.status = "请重新选择有效的源和目标仓库"
		return
	}
	cfg := s.config()
	if err := cfg.Validate(); err != nil {
		s.status = err.Error()
		return
	}
	if execute && !s.validPlan(m) {
		s.status = "配置已改变，请重新预览"
		return
	}
	srcConfig, dstConfig := s.source, s.target
	srcAnon, dstAnon := !s.sourceSaved, !s.targetSaved
	var plan syncer.Plan
	if execute {
		plan = *s.plan
	} else {
		s.plan = nil
		s.retrying = false
		s.results = nil
	}
	m.localBusy = true
	s.status = "正在执行..."
	kind := "sync-plan"
	if execute {
		kind = "sync"
	}
	lane := task.LaneRemote
	if execute && cfg.Mode == syncer.Local {
		lane = task.LaneCAS
	}
	id, ctx, ready, queueErr := m.tasks.Enqueue(context.Background(), kind, srcConfig.Name+" → "+dstConfig.Name, lane)
	if queueErr != nil {
		m.localBusy = false
		s.status = queueErr.Error()
		return
	}
	s.taskID = id
	if execute {
		s.previewOpen = false
	} else {
		s.previewOpen = true
	}
	s.status = fmt.Sprintf("已加入队列 #%d", id)
	go func() {
		if err := task.WaitTurn(ctx, ready); err != nil {
			m.invalidator.Post(func() { m.localBusy = false; s.taskID = 0; s.status = "任务已取消" })
			m.tasks.Finish(id, err, "任务已取消")
			m.invalidator.Invalidate()
			return
		}
		src, creds, err := syncClient(srcConfig, srcAnon)
		var dst *registry.Client
		if err == nil {
			dst, _, err = syncClient(dstConfig, dstAnon)
		}
		var results []syncer.Result
		if err == nil {
			if execute {
				last := time.Now()
				previous, currentItem := int64(0), 0
				results, err = syncer.Execute(ctx, plan, src, dst, m.images, func(i, n int, e syncer.Entry, done, total int64) {
					now := time.Now()
					if i != currentItem {
						currentItem = i
						last = now
						previous = 0
					}
					elapsed := now.Sub(last)
					if elapsed < 200*time.Millisecond && done != 0 {
						return
					}
					speed := float64(0)
					if elapsed > 0 && done >= previous {
						speed = float64(done-previous) / elapsed.Seconds() / (1 << 20)
					}
					last, previous = now, done
					m.tasks.TransferProgress(id, done, total, speed)
					line := fmt.Sprintf("%d/%d · %s:%s → %s:%s · %.2f MiB", i, n, e.SourceRepo, e.SourceTag, e.TargetRepo, e.TargetTag, float64(done)/(1<<20))
					m.invalidator.Post(func() { s.status = line })
				}, nil)
			} else {
				opts := registry.CatalogOptions{Provider: srcConfig.Provider, APIAddress: srcConfig.APIAddress, Namespace: srcConfig.Namespace}
				plan, err = syncer.Build(ctx, cfg, src, dst, opts, creds)
			}
		}
		summary := ""
		if execute {
			count := map[string]int{}
			for _, r := range results {
				count[r.Status]++
			}
			summary = fmt.Sprintf("已复制 %d · 相同 %d · 跳过 %d · 冲突 %d · 失败 %d · 取消 %d · 未执行 %d", count["copied"], count["same"], count["skip"], count["conflict"], count["failed"], count["cancelled"], len(plan.Entries)-len(results))
		} else if err == nil {
			count := map[string]int{}
			for _, e := range plan.Entries {
				count[e.Action]++
			}
			summary = fmt.Sprintf("共 %d 项：新增 %d · 相同 %d · 覆盖 %d · 跳过 %d · 冲突 %d", len(plan.Entries), count["copy"], count["same"], count["overwrite"], count["skip"], count["conflict"])
		}
		if err != nil {
			if summary != "" {
				summary += "；"
			}
			summary += err.Error()
		}
		var items []v1.Descriptor
		var listErr error
		refreshLocal := execute && cfg.Mode == syncer.Local
		if refreshLocal {
			items, listErr = m.images.List()
		}
		m.invalidator.Post(func() {
			m.localBusy = false
			s.taskID = 0
			s.status = summary
			if refreshLocal && listErr == nil {
				m.localItems = items
			}
			if execute {
				s.results = results
				retry := syncer.RetryPlan(plan, results)
				s.plan = nil
				s.retrying = false
				if len(retry.Entries) > 0 {
					s.plan = &retry
					s.retrying = true
					s.status += fmt.Sprintf("；可按原 Digest 重试 %d 项（重新检查目标）", len(retry.Entries))
				}
			} else if err == nil {
				s.plan = &plan
				s.planSource = srcConfig
				s.planTarget = dstConfig
				s.planSrcAnon = srcAnon
				s.planDstAnon = dstAnon
			}
		})
		m.tasks.Finish(id, err, summary)
		m.invalidator.Invalidate()
	}()
}

func (s *syncPage) view(c ui.C, m *model) {
	if !s.authInitialized {
		s.sourceSaved = true
		s.targetSaved = true
		s.authInitialized = true
	}
	busy := m.localBusy || m.browser.busy
	if !s.profilesLoaded {
		s.initializeProfiles(m)
	}
	if !busy && s.profileChoice != s.profileName {
		s.selectProfile(m, s.profileChoice)
	}
	if s.mode == "" {
		s.mode = syncer.Direct
	}
	if s.policy == "" {
		s.policy = syncer.Report
	}
	choices := append([]database.Registry{{Name: "请选择仓库"}}, m.registries...)
	label := func(r database.Registry) string {
		if r.ID == 0 {
			return L("请选择仓库")
		}
		return r.Name + " · " + r.Address
	}
	valid := func(r database.Registry) bool {
		for _, item := range choices {
			if item == r {
				return true
			}
		}
		return false
	}
	if !busy {
		if !valid(s.source) {
			s.source = choices[0]
		}
		if !valid(s.target) {
			s.target = choices[0]
		}
	}
	s.templateBar(c, m, busy)
	ui.Divider(c)
	// Viva paints scrollbars over the viewport's right edge. Reserve a
	// gutter so the textarea, its resize handle and other form controls
	// remain inside the content area even when the page needs scrolling.
	ui.Scroll(c.Key("sync-form-scroll")).Grow(1).MinWidth(0).PadRight(14).ScrollbarSize(8).Scrollbars().Gap(14).Children(func() {
		ui.Row(c).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				ui.Label(c, L("源仓库"))
				ui.Select(c.Key("sync-source"), &s.source, choices, label).FillWidth().Height(modalFieldHeight).Disabled(busy)
				ui.Switch(c.Key("sync-source-auth"), &s.sourceSaved, L("使用保存凭据")).Disabled(busy)
			})
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				ui.Label(c, L("目标仓库"))
				ui.Select(c.Key("sync-target"), &s.target, choices, label).FillWidth().Height(modalFieldHeight).Disabled(busy)
				ui.Switch(c.Key("sync-target-auth"), &s.targetSaved, L("使用保存凭据")).Disabled(busy)
			})
		})
		ui.Column(c).FillWidth().MinWidth(0).Gap(6).Children(func() {
			ui.Label(c, L("镜像列表（每行一项）"))
			ui.TextArea(c.Key("sync-selection"), &s.selection, L("镜像列表（每行一项）"), L("library/nginx:latest\nlibrary/redis:*\nproject/*\nrepo:tag => new/repo:tag")).FillWidth().MinWidth(0).Height(s.selectionResize.height()).ReadOnly(busy)
			s.selectionResize.view(c)
		})
		s.mappingView(c, busy)
		ui.Row(c).Items(ui.Center).Gap(12).Children(func() {
			ui.Text(c, L("同步模式")).Width(100).Muted()
			ui.Choice(c.Key("sync-mode"), &s.mode, []syncer.Mode{syncer.Direct, syncer.Local}, func(mode syncer.Mode) string {
				if mode == syncer.Local {
					return L("本地中转")
				}
				return L("流式直传")
			}).Width(360).Height(modalFieldHeight).Disabled(busy).DisabledOptions([]bool{busy, busy})
		})
		ui.Row(c).Items(ui.Center).Gap(12).Children(func() {
			ui.Text(c, L("冲突策略")).Width(100).Muted()
			ui.Choice(c.Key("sync-policy"), &s.policy, []syncer.Policy{syncer.Report, syncer.Skip, syncer.Overwrite}, func(policy syncer.Policy) string {
				switch policy {
				case syncer.Skip:
					return L("跳过冲突")
				case syncer.Overwrite:
					return L("允许覆盖")
				default:
					return L("报告冲突")
				}
			}).Width(360).Height(modalFieldHeight).Disabled(busy).DisabledOptions([]bool{busy, busy, busy})
		})
	})
	ui.Divider(c)
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c.Key("sync-preview"), L("预览同步计划")).Height(modalFieldHeight).Disabled(busy).Clicked() {
			s.run(m, false)
		}
		if s.retrying && s.validPlan(m) && !busy {
			if ui.Button(c.Key("sync-retry-preview"), L("预览重试计划")).Height(modalFieldHeight).Outline().Clicked() {
				s.previewOpen = true
			}
		}
		if len(s.results) > 0 {
			if ui.Button(c.Key("sync-results"), L("查看执行结果")).Height(modalFieldHeight).Outline().Disabled(busy).Clicked() {
				s.resultOpen = true
			}
		}
		ui.Spacer(c)
		if ui.Button(c.Key("sync-cancel"), L("取消同步")).Height(modalFieldHeight).Outline().Disabled(s.taskID == 0).Clicked() {
			m.tasks.Cancel(s.taskID)
		}
	})
	if s.plan != nil && !s.validPlan(m) {
		ui.Text(c, L("配置已变化，请重新预览同步计划。")).Muted()
	}
	if s.status != "" {
		ui.Paragraph(c, L(s.status), 3)
	}
}
