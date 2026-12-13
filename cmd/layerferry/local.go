package main

import (
	"context"
	"fmt"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/store"
	"layerferry/internal/task"
	"strings"
)

var trashIcon = lineIcon(gfx.MoveTo(3, 6), gfx.LineTo(21, 6), gfx.MoveTo(9, 6), gfx.LineTo(9, 3), gfx.LineTo(15, 3), gfx.LineTo(15, 6), gfx.MoveTo(5, 6), gfx.LineTo(6, 20), gfx.LineTo(18, 20), gfx.LineTo(19, 6), gfx.MoveTo(10, 10), gfx.LineTo(10, 16), gfx.MoveTo(14, 10), gfx.LineTo(14, 16))

type localDialog struct {
	open, ready          bool
	kind, source, status string
	parts                referenceParts
}

func (m *model) localRun(op, ref, target string) bool {
	if m.localBusy || m.browser.busy {
		return false
	}
	m.localBusy = true
	if op == "detail" {
		m.localDetail = "正在加载镜像详情..."
	} else if op != "preview" && op != "retag" {
		m.localStatus = "正在处理..."
	}
	id, ctx, ready, queueErr := m.tasks.Enqueue(context.Background(), op, ref, task.LaneCAS)
	if queueErr != nil {
		m.localBusy = false
		if op == "preview" || op == "retag" || op == "gc" {
			m.localDialog.status = queueErr.Error()
		} else if op == "detail" {
			m.localDetail = queueErr.Error()
		} else {
			m.localStatus = queueErr.Error()
		}
		return false
	}
	go func() {
		var list []v1.Descriptor
		message := ""
		err := task.WaitTurn(ctx, ready)
		if err == nil {
			switch op {
			case "detail":
				var d store.Detail
				d, err = m.images.Details(ctx, ref)
				if err == nil {
					message = fmt.Sprintf("%s\nDigest: %s\nMediaType: %s\n平台：%s\nBlob：%d · %.2f MiB", d.Reference, d.Digest, d.MediaType, strings.Join(d.Platforms, ", "), d.BlobCount, float64(d.Size)/(1<<20))
				}
			case "retag":
				err = m.images.Retag(ref, target)
				message = "已添加本地 Tag：" + target
			case "remove":
				err = m.images.Remove(ref)
				message = "已删除引用：" + ref
			case "preview", "gc":
				var result store.GCResult
				result, err = m.images.GC(ctx, op == "preview")
				prefix := "预计可回收"
				if op == "gc" {
					prefix = "已回收"
				}
				message = fmt.Sprintf("%s%d个Blob、%d个残留临时文件，%.2fMiB", prefix, result.Blobs, result.StagingFiles, float64(result.Bytes)/(1<<20))
			case "refresh":
				message = "本地列表已刷新"
			}
			var listErr error
			list, listErr = m.images.List()
			if err == nil {
				err = listErr
			}
		}
		if err != nil {
			message = err.Error()
		}
		m.invalidator.Post(func() {
			m.localBusy = false
			if list != nil || err == nil {
				m.localItems = list
			}
			switch op {
			case "detail":
				if m.localSelected == ref {
					m.localDetail = message
				}
			case "preview":
				if m.localDialog.open && m.localDialog.kind == "gc" {
					m.localDialog.status = message
					m.localDialog.ready = err == nil
				}
			case "gc", "retag":
				if err == nil {
					m.localDialog.open = false
					m.localStatus = message
				} else {
					m.localDialog.status = message
					if op == "gc" {
						m.localDialog.ready = false
					}
				}
			case "remove":
				m.localStatus = message
				if err == nil && m.localSelected == ref {
					m.localSelected = ""
					m.localDetail = ""
				}
			default:
				m.localStatus = message
			}
		})
		m.tasks.Finish(id, err, message)
		m.invalidator.Invalidate()
	}()
	return true
}

func (m *model) openTagDialog() {
	if m.localSelected == "" || m.localBusy || m.browser.busy {
		return
	}
	parts, err := splitLocalReference(m.localSelected)
	if err != nil {
		m.localStatus = err.Error()
		return
	}
	m.localDialog = localDialog{open: true, kind: "tag", source: m.localSelected, parts: parts}
}

func (m *model) localModal(c ui.C) {
	d := &m.localDialog
	if !d.open {
		return
	}
	busy := m.localBusy
	if d.kind == "gc" {
		ui.Modal(c, &d.open, L("垃圾回收"), ui.ModalSpec{Width: 500, Height: 360, NoClose: busy}, func() {
			modalForm(c, func() {
				ui.Text(c, L("回收预览")).Bold()
				modalStatus(c, d.status)
				modalSection(c, "操作确认")
				ui.Paragraph(c, L("确认执行垃圾回收？仅清理无引用 Blob 和残留临时文件，不影响远程仓库。执行时重新检查引用。"), 4)
			})
		}, func() {
			if ui.Button(c, L("取消")).Outline().Disabled(busy).Clicked() {
				d.open = false
			}
			if ui.Button(c, L("确认执行")).Destructive().Disabled(busy || !d.ready).Clicked() {
				m.localRun("gc", "", "")
			}
		})
	} else if d.kind == "tag" {
		ui.Modal(c, &d.open, L("添加Tag"), ui.ModalSpec{Width: 560, Height: 450, NoClose: busy}, func() {
			modalForm(c, func() {
				ui.Text(c, L("镜像引用")).Bold()
				modalInput(c, "地址 (base url)", &d.parts.Base, "registry.example.com:5000", busy, "")
				modalInput(c, "名称", &d.parts.Repo, "library/nginx", busy, "保留原镜像引用，仅创建新的本地引用。")
				modalInput(c, "Tag", &d.parts.Tag, "latest", busy, "")
				modalStatus(c, d.status)
			})
		}, func() {
			if ui.Button(c, L("取消")).Outline().Disabled(busy).Clicked() {
				d.open = false
			}
			if ui.Button(c, L("确认")).Disabled(busy).Clicked() {
				target, err := d.parts.reference()
				if err != nil {
					d.status = err.Error()
				} else {
					m.localRun("retag", d.source, target)
				}
			}
		})
	}
}

// Query-only and local management jobs are not transfer jobs.
func (m *model) activeTransferIDs() []uint64 {
	var ids []uint64
	for _, r := range m.tasks.Snapshot() {
		if !r.Cancellable || (r.State != task.Queued && r.State != task.Running) {
			continue
		}
		switch r.Kind {
		case "pull", "import", "export", "push", "sync":
			ids = append(ids, r.ID)
		}
	}
	return ids
}

func (m *model) localView(c ui.C) {
	busy := m.localBusy || m.browser.busy
	if m.localSelected != "" && !busy {
		exists := false
		for _, d := range m.localItems {
			if store.Ref(d) == m.localSelected {
				exists = true
				break
			}
		}
		if !exists {
			m.localSelected = ""
			m.localDetail = ""
		}
	}
	ui.Text(c, L(fmt.Sprintf("已保存镜像：%d", len(m.localItems)))).Bold()
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, L("导入 / 导出 / 上传")).Clicked() {
			m.page = "镜像传输"
			if m.localSelected != "" {
				m.transfer.refs = map[string]bool{m.localSelected: true}
			}
		}
		if ui.Button(c, L("刷新")).Disabled(busy).Clicked() {
			m.localRun("refresh", "", "")
		}
		if ui.Button(c, L("垃圾回收")).Disabled(busy).Clicked() {
			m.localDialog = localDialog{open: true, kind: "gc", status: "正在计算预计可回收空间..."}
			m.localRun("preview", "", "")
		}
		if ui.Button(c, L("添加Tag")).Disabled(busy || m.localSelected == "").Clicked() {
			m.openTagDialog()
		}
		ui.Spacer(c)
		ids := m.activeTransferIDs()
		if ui.Button(c, L("取消传输")).Outline().Tooltip(L("取消当前运行及排队中的镜像传输任务")).Disabled(len(ids) == 0).Clicked() {
			for _, id := range ids {
				m.tasks.Cancel(id)
			}
		}
	})
	if m.localStatus != "" {
		ui.Paragraph(c, L(m.localStatus), 2)
	}
	ui.Scroll(c).Grow(1).Gap(8).Children(func() {
		for _, d := range m.localItems {
			ref := store.Ref(d)
			ui.Row(c.Key("local-"+ref)).FillWidth().Pad(10).Gap(10).Items(ui.Center).Background(c.Theme().Card).Border(1, c.Theme().Border).Radius(8).Children(func() {
				ui.Icon(c, brandIcon).Size(22, 22).Color(c.Theme().MutedForeground)
				btn := ui.Button(c, ref).Grow(1).Disabled(busy)
				if m.localSelected != ref {
					btn.Ghost()
				} else {
					btn.Secondary().Background(c.Theme().Accent).Color(c.Theme().AccentForeground)
				}
				if btn.Clicked() {
					m.localSelected = ref
					m.localRun("detail", ref, "")
				}
				ui.Text(c, d.Digest.String()).Muted().FontSize(12).MaxWidth(260).Ellipsis().EllipsisTooltip(true)
				if ui.Button(c, L("删除引用")).Icon(trashIcon).IconOnly().Ghost().Color(c.Theme().Danger).Tooltip(L("删除引用")).Disabled(busy).Clicked() {
					m.localRun("remove", ref, "")
				}
			})
		}
		if len(m.localItems) == 0 {
			ui.Text(c, L("尚无本地镜像，请先拉取或导入。")).Muted()
		}
	})
	if m.localSelected != "" {
		ui.Divider(c)
		ui.Column(c).FillWidth().Pad(12).Gap(4).Background(c.Theme().Card).Border(1, c.Theme().Border).Radius(8).Children(func() {
			ui.Paragraph(c, L(m.localDetail), 6)
		})
	}
}
