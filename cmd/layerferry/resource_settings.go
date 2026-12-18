package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"layerferry/internal/store"
	"math"
	"strconv"
	"strings"
	"time"
)

const resourceSettingsKey = "resource_limits_v1"

type resourceSettings struct {
	Storage      store.Limits
	IdleSeconds  int64
	QuerySeconds int64
}

func defaultResourceSettings() resourceSettings {
	return resourceSettings{Storage: store.DefaultLimits(), IdleSeconds: int64(registry.DefaultBodyIdleTimeout / time.Second), QuerySeconds: 45}
}
func (r resourceSettings) validate() error {
	if err := r.Storage.Validate(); err != nil {
		return err
	}
	if r.IdleSeconds < 1 || r.IdleSeconds > 3600 {
		return errors.New("网络读取空闲超时必须为 1–3600 秒")
	}
	if r.QuerySeconds < 5 || r.QuerySeconds > 3600 {
		return errors.New("远程查询超时必须为 5–3600 秒")
	}
	return nil
}
func loadResourceSettings(db *database.Store) (resourceSettings, error) {
	r := defaultResourceSettings()
	raw, err := db.Setting(resourceSettingsKey)
	if err != nil {
		return r, err
	}
	if raw != "" {
		if err = json.Unmarshal([]byte(raw), &r); err != nil {
			return r, err
		}
	}
	return r, r.validate()
}

type resourceEditor struct {
	initialized                      bool
	storage, pull, free, idle, query string
	status, usage                    string
}

func (e *resourceEditor) load(r resourceSettings) {
	e.storage = strconv.FormatInt(r.Storage.MaxStorageBytes/store.GiB, 10)
	e.pull = strconv.FormatInt(r.Storage.MaxPullBytes/store.GiB, 10)
	e.free = strconv.FormatInt(r.Storage.MinFreeBytes/store.GiB, 10)
	e.idle = strconv.FormatInt(r.IdleSeconds, 10)
	e.query = strconv.FormatInt(r.QuerySeconds, 10)
	e.initialized = true
}
func (e *resourceEditor) parse() (resourceSettings, error) {
	r := defaultResourceSettings()
	vals := []string{e.storage, e.pull, e.free}
	fields := []string{"镜像存储上限", "单次拉取上限", "磁盘保留空间"}
	out := []*int64{&r.Storage.MaxStorageBytes, &r.Storage.MaxPullBytes, &r.Storage.MinFreeBytes}
	for i, value := range vals {
		n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil || n < 0 || n > math.MaxInt64/store.GiB || (i < 2 && n == 0) {
			return r, fmt.Errorf("%s 必须为有效整数 GiB", fields[i])
		}
		*out[i] = n * store.GiB
	}
	n, err := strconv.ParseInt(strings.TrimSpace(e.idle), 10, 64)
	if err != nil {
		return r, errors.New("请输入有效的网络空闲超时秒数")
	}
	r.IdleSeconds = n
	n, err = strconv.ParseInt(strings.TrimSpace(e.query), 10, 64)
	if err != nil {
		return r, errors.New("请输入有效的远程查询超时秒数")
	}
	r.QuerySeconds = n
	return r, r.validate()
}
func (m *model) resourceView(c ui.C) {
	e := &m.resourceEditor
	if !e.initialized {
		e.load(defaultResourceSettings())
	}
	settingsSection(c, "容量与网络保护", func() {
		for i, row := range []struct {
			title, description string
			value              *string
			placeholder        string
		}{
			{"镜像存储上限 (GiB)", "本地镜像内容存储的容量上限。", &e.storage, "100"},
			{"单次拉取上限 (GiB)", "限制单次镜像拉取占用的空间。", &e.pull, "20"},
			{"磁盘保留空间 (GiB)", "为系统和其他应用保留可用磁盘空间。", &e.free, "2"},
			{"读取空闲超时 (秒)", "网络连续未收到响应数据时的超时限制。", &e.idle, "60"},
			{"远程查询超时 (秒)", "目录、Tag 和镜像详情等远程查询的单次超时。", &e.query, "45"},
		} {
			if i > 0 {
				ui.Divider(c)
			}
			settingsRow(c, row.title, row.description, func() {
				ui.TextField(c.Key("resource-"+row.title), row.value, L(row.title), row.placeholder).Width(220)
			})
		}
		ui.Divider(c)
		settingsRow(c, "保护设置", "超限将拒绝新数据写入，不自动删除已有镜像；已存在的完整 Blob 可复用。修改需重启。", func() {
			ui.Row(c).Gap(6).Children(func() {
				if ui.Button(c, L("保存保护设置")).Clicked() {
					r, err := e.parse()
					if err == nil {
						var b []byte
						b, err = json.Marshal(r)
						if err == nil {
							err = m.store.SetSetting(resourceSettingsKey, string(b))
							if err == nil {
								m.queryTimeout = time.Duration(r.QuerySeconds) * time.Second
								_ = registry.SetBodyIdleTimeout(time.Duration(r.IdleSeconds) * time.Second)
							}
						}
					}
					if err != nil {
						e.status = err.Error()
					} else {
						e.status = "保存成功，远程查询和网络空闲超时立即生效；容量限制下次启动生效。"
					}
				}
				if ui.Button(c, L("恢复保护默认值")).Outline().Clicked() {
					e.load(defaultResourceSettings())
					e.status = "已恢复输入框默认值，请保存。"
				}
				if ui.Button(c, L("查看磁盘用量")).Outline().Disabled(m.localBusy || m.browser.busy || m.images == nil || m.tasks.ActiveCount() > 0).Clicked() {
					u, err := m.images.Usage()
					if err != nil {
						e.usage = err.Error()
					} else {
						e.usage = fmt.Sprintf("镜像目录已用 %.2f GiB / %.2f GiB · 所在磁盘剩余 %.2f GiB", float64(u.StoredBytes)/float64(store.GiB), float64(m.images.Limits().MaxStorageBytes)/float64(store.GiB), float64(u.FreeBytes)/float64(store.GiB))
					}
				}
			})
		})
		if m.images != nil {
			l := m.images.Limits()
			settingsNotice(c, fmt.Sprintf("当前生效：存储 %d GiB · 单次拉取 %d GiB · 保留 %d GiB", l.MaxStorageBytes/store.GiB, l.MaxPullBytes/store.GiB, l.MinFreeBytes/store.GiB))
		}
		settingsNotice(c, e.usage)
		settingsNotice(c, e.status)
	})
}
