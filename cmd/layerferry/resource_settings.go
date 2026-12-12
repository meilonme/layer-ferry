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
	Storage     store.Limits
	IdleSeconds int64
}

func defaultResourceSettings() resourceSettings {
	return resourceSettings{Storage: store.DefaultLimits(), IdleSeconds: int64(registry.DefaultBodyIdleTimeout / time.Second)}
}
func (r resourceSettings) validate() error {
	if err := r.Storage.Validate(); err != nil {
		return err
	}
	if r.IdleSeconds < 1 || r.IdleSeconds > 3600 {
		return errors.New("网络读取空闲超时必须为 1–3600 秒")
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
	initialized               bool
	storage, pull, free, idle string
	status, usage             string
}

func (e *resourceEditor) load(r resourceSettings) {
	e.storage = strconv.FormatInt(r.Storage.MaxStorageBytes/store.GiB, 10)
	e.pull = strconv.FormatInt(r.Storage.MaxPullBytes/store.GiB, 10)
	e.free = strconv.FormatInt(r.Storage.MinFreeBytes/store.GiB, 10)
	e.idle = strconv.FormatInt(r.IdleSeconds, 10)
	e.initialized = true
}
func (e *resourceEditor) parse() (resourceSettings, error) {
	r := resourceSettings{}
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
	return r, r.validate()
}
func (m *model) resourceView(c ui.C) {
	e := &m.resourceEditor
	if !e.initialized {
		e.load(defaultResourceSettings())
	}
	ui.Column(c).FillWidth().Pad(12).Gap(6).Background(c.Theme().Card).Border(1, c.Theme().Border).Radius(8).Children(func() {
		ui.Text(c, L("容量与网络保护")).Bold().FontSize(16)
		ui.Row(c).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Children(func() { field(c, "镜像存储上限 (GiB)", &e.storage, "100", false) })
			ui.Column(c).Grow(1).Children(func() { field(c, "单次拉取上限 (GiB)", &e.pull, "20", false) })
		})
		ui.Row(c).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Children(func() { field(c, "磁盘保留空间 (GiB)", &e.free, "2", false) })
			ui.Column(c).Grow(1).Children(func() { field(c, "读取空闲超时 (秒)", &e.idle, "60", false) })
		})
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, L("保存保护设置")).Clicked() {
				r, err := e.parse()
				if err == nil {
					var b []byte
					b, err = json.Marshal(r)
					if err == nil {
						err = m.store.SetSetting(resourceSettingsKey, string(b))
					}
				}
				if err != nil {
					e.status = err.Error()
				} else {
					e.status = "保存成功，下次启动生效；不会自动清理已有镜像。"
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
		if m.images != nil {
			l := m.images.Limits()
			ui.Text(c, L(fmt.Sprintf("当前生效：存储 %d GiB · 单次拉取 %d GiB · 保留 %d GiB", l.MaxStorageBytes/store.GiB, l.MaxPullBytes/store.GiB, l.MinFreeBytes/store.GiB))).Muted()
		}
		if e.usage != "" {
			ui.Paragraph(c, L(e.usage), 2)
		}
		if e.status != "" {
			ui.Paragraph(c, L(e.status), 3)
		}
		ui.Paragraph(c, L("超限将拒绝新数据写入，不自动删除已有镜像；已存在的完整 Blob 可复用。修改需重启。"), 2)
	})
}
