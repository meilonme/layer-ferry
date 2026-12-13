package main

import (
	"context"
	"errors"
	"fmt"
	"layerferry/internal/credential"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"layerferry/internal/store"
	"layerferry/internal/task"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type transferPage struct {
	refs                 map[string]bool
	files                []string
	outputDir, extension string
	format               store.ArchiveFormat
	target               database.Registry
	username             string
	password             ui.Field
	anonymous            bool
	status               string
	modalOpen            bool
	modalKind            string
}
type transferItem struct{ Ref, Repo, Tag, Filename string }

func (t *transferPage) selected(m *model) []string {
	out := []string{}
	for _, d := range m.localItems {
		if t.refs[store.Ref(d)] {
			out = append(out, store.Ref(d))
		}
	}
	return out
}

// Preserve the repository namespace, flattening its separators for Windows.
// Reject collisions rather than silently replacing an unrelated archive.
func archiveName(repo, tag, extension string) (string, error) {
	if extension != ".tar" && extension != ".tar.gz" {
		return "", errors.New("无效的输出文件格式")
	}
	file := strings.ReplaceAll(repo, "/", "_") + "_" + tag + extension
	if strings.ContainsAny(file, "<>:\"/\\|?*") || strings.ContainsRune(file, 0) || len(file) > 255 {
		return "", errors.New("镜像名称不能生成有效的 Windows 文件名")
	}
	stem := strings.ToUpper(strings.SplitN(file, ".", 2)[0])
	if stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" || len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '1' && stem[3] <= '9' {
		file = "_" + file
	}
	if len(file) > 255 {
		return "", errors.New("导出文件名过长")
	}
	return file, nil
}
func planTransfer(refs []string, op, dir, extension string) ([]transferItem, error) {
	if len(refs) == 0 {
		return nil, errors.New("请至少选择一个本地镜像")
	}
	if op == "export" {
		if !filepath.IsAbs(dir) {
			return nil, errors.New("请选择有效的保存目录")
		}
		info, err := os.Stat(dir)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, errors.New("保存路径不是目录")
		}
	}
	items := []transferItem{}
	seen := map[string]string{}
	for _, ref := range refs {
		parts, err := splitLocalReference(ref)
		if err != nil {
			return nil, err
		}
		item := transferItem{Ref: ref, Repo: parts.Repo, Tag: parts.Tag}
		key := parts.Repo + ":" + parts.Tag
		if op == "export" {
			file, err := archiveName(parts.Repo, parts.Tag, extension)
			if err != nil {
				return nil, err
			}
			item.Filename = filepath.Join(dir, file)
			key = strings.ToLower(file)
		}
		if previous, ok := seen[key]; ok {
			return nil, fmt.Errorf("目标名称冲突：%s 与 %s", previous, ref)
		}
		seen[key] = ref
		if op == "export" {
			if _, err = os.Lstat(item.Filename); err == nil {
				return nil, fmt.Errorf("导出文件已存在，不覆盖：%s", item.Filename)
			} else if !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		}
		items = append(items, item)
	}
	return items, nil
}
func (t *transferPage) run(m *model, op string) {
	if m.localBusy || m.browser.busy {
		return
	}
	refs := t.selected(m)
	files := append([]string(nil), t.files...)
	format, extension := t.format, t.extension
	target, user, pass, anon := t.target, strings.TrimSpace(t.username), t.password.Text(), t.anonymous
	if format == "" {
		format = store.DockerArchive
	}
	if extension == "" {
		extension = ".tar"
	}
	var items []transferItem
	var err error
	if op == "import" {
		if len(files) == 0 {
			return
		}
	} else {
		items, err = planTransfer(refs, op, strings.TrimSpace(t.outputDir), extension)
		if err != nil {
			t.status = err.Error()
			return
		}
	}
	if op == "export" {
		if format != store.DockerArchive && format != store.OCIArchive {
			t.status = "无效的归档格式"
			return
		}
		if format == store.DockerArchive {
			for _, d := range m.localItems {
				if t.refs[store.Ref(d)] && d.MediaType.IsIndex() {
					t.status = "多架构镜像请选择 OCI Archive：" + store.Ref(d)
					return
				}
			}
		}
	}
	if op == "push" {
		valid := false
		for _, r := range m.registries {
			if r == target && r.ID != 0 {
				valid = true
				break
			}
		}
		if !valid {
			t.status = "请选择有效的目标仓库"
			return
		}
		if !anon && (user == "") != (pass == "") {
			t.status = "临时鉴权需同时填写用户名和密码 / Token，或全部留空"
			return
		}
		// Different source repositories can map to the same Docker Hub target.
		mapped := map[string]bool{}
		for i := range items {
			items[i].Repo = registry.NormalizeRepository(target.Address, items[i].Repo)
			key := items[i].Repo + ":" + items[i].Tag
			if mapped[key] {
				t.status = "目标 Tag 重复：" + key
				return
			}
			mapped[key] = true
		}
	}
	label := fmt.Sprintf("%d 个镜像", len(refs))
	count := len(items)
	if op == "import" {
		label = fmt.Sprintf("%d 个归档", len(files))
		count = len(files)
	} else if op == "push" {
		label += " → " + target.Address
	}
	id, ctx, ready, queueErr := m.tasks.Enqueue(context.Background(), op, label, task.LaneCAS)
	if queueErr != nil {
		t.status = queueErr.Error()
		return
	}
	m.localBusy = true
	t.status = fmt.Sprintf("已加入队列 #%d", id)
	t.modalOpen = false
	t.username = ""
	t.password.SetText("")
	t.files = nil
	go func() {
		err := task.WaitTurn(ctx, ready)
		completed, added := 0, 0
		var processed, total, base, previous int64
		last := time.Now()
		update := func(done, max int64) {
			processed, total = done, max
			now := time.Now()
			elapsed := now.Sub(last)
			if elapsed < 200*time.Millisecond {
				return
			}
			speed := float64(done-previous) / elapsed.Seconds() / (1 << 20)
			if speed < 0 {
				speed = 0
			}
			last, previous = now, done
			m.tasks.TransferProgress(id, done, max, speed)
			line := fmt.Sprintf("%s：%d/%d · 已处理 %.2f MiB · %.2f MiB/s", op, completed, count, float64(done)/(1<<20), speed)
			m.invalidator.Post(func() { t.status = line })
		}
		add := func(n int64) { update(processed+n, 0) }
		var client *registry.Client
		if err == nil && op == "push" {
			creds := registry.Credentials{}
			if !anon {
				creds = registry.Credentials{Username: user, Password: pass}
				if user == "" && pass == "" && strings.HasPrefix(target.Address, "https://") {
					creds, err = credential.Load(target.Address)
					if errors.Is(err, app.ErrSecretNotFound) {
						err = nil
						creds = registry.Credentials{}
					}
				}
			}
			if err == nil {
				client, err = registry.NewClientWithOptions(target.Address, creds, registry.ClientOptions{CAFile: target.CAFile, TrustedOrigins: target.TrustedOrigins})
			}
		}
		if err == nil && op == "import" {
			for _, file := range files {
				if err = ctx.Err(); err != nil {
					break
				}
				var imported []string
				imported, err = m.images.Import(ctx, file, add)
				if err != nil {
					err = fmt.Errorf("%s: %w", filepath.Base(file), err)
					break
				}
				completed++
				added += len(imported)
			}
		} else if err == nil {
			for _, item := range items {
				if err = ctx.Err(); err != nil {
					break
				}
				if op == "export" {
					err = m.images.Export(ctx, []string{item.Ref}, item.Filename, format, extension == ".tar.gz", add)
				} else {
					var dest *registry.PushTarget
					dest, err = client.PushTarget(item.Repo, item.Tag, false)
					if err == nil {
						base = processed
						err = m.images.Push(ctx, item.Ref, dest, func(done, max int64) { update(base+done, 0) })
					}
				}
				if err != nil {
					err = fmt.Errorf("%s: %w", item.Ref, err)
					break
				}
				completed++
			}
		}
		message := fmt.Sprintf("已完成 %d/%d 项", completed, count)
		switch op {
		case "import":
			message += fmt.Sprintf("导入，新增 %d 个引用", added)
		case "export":
			message += "导出"
		case "push":
			message += "上传（包含相同 Digest 跳过）"
		}
		if err != nil {
			message += "；已停止后续操作：" + err.Error()
		}
		m.tasks.TransferProgress(id, processed, total, 0)
		list, listErr := m.images.List()
		if err == nil && listErr != nil {
			err = listErr
			message += "；刷新列表失败：" + err.Error()
		}
		m.invalidator.Post(func() {
			m.localBusy = false
			t.status = message
			m.localStatus = message
			if listErr == nil {
				m.localItems = list
			}
		})
		m.tasks.Finish(id, err, message)
		m.invalidator.Invalidate()
	}()
}
func (t *transferPage) openModal(m *model, kind string) {
	if m.localBusy || m.browser.busy || m.dialogs.pending || len(t.selected(m)) == 0 {
		return
	}
	t.modalKind = kind
	t.modalOpen = true
	t.status = ""
	if kind == "push" {
		t.password.Secure = true
		t.username = ""
		t.password.SetText("")
		t.anonymous = false
	}
	if t.format == "" {
		t.format = store.DockerArchive
	}
	if t.extension == "" {
		t.extension = ".tar"
	}
}

// A drawn checkbox keeps a single click target for the entire image row.
// Unlike text glyphs, its dimensions and rounded corners are independent of
// the active font and language.
var transferCheckIcon = gfx.Icon{
	ViewBox: 24, Stroke: 2.6, Cap: gfx.CapRound, Join: gfx.JoinRound,
	Commands: []gfx.PathCommand{gfx.MoveTo(5, 12), gfx.LineTo(10, 17), gfx.LineTo(19, 7)},
}

func transferCheckmark(c ui.C, selected bool) {
	theme := c.Theme()
	background, border := theme.Card, theme.MutedForeground
	if selected {
		background, border = theme.Primary, theme.Primary
	}
	ui.Column(c).Size(20, 20).Radius(5).Background(background).Border(1, border).Center().Children(func() {
		if selected {
			ui.Icon(c, transferCheckIcon).Size(15, 15).Color(theme.PrimaryForeground)
		}
	})
}

func (t *transferPage) view(c ui.C, m *model) {
	busy := m.localBusy || m.browser.busy || m.dialogs.pending || t.modalOpen
	if t.refs == nil {
		t.refs = map[string]bool{}
	}
	count := len(t.selected(m))
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, L("导入镜像")).Disabled(busy).Clicked() {
			m.dialogs.chooseFiles(c, app.OpenFileOptions{Title: "导入镜像归档", AllowMultiple: true, Filters: []app.FileFilter{{Name: "TAR 镜像包", Pattern: "*.tar;*.tar.gz;*.tgz"}}}, func(paths []string) { t.files = paths; t.run(m, "import") }, &t.status)
		}
		if ui.Button(c, L("导出镜像")).Disabled(busy || count == 0).Clicked() {
			t.openModal(m, "export")
		}
		if ui.Button(c, L("上传镜像")).Disabled(busy || count == 0).Clicked() {
			t.openModal(m, "push")
		}
		ui.Spacer(c)
		ui.Text(c, L(fmt.Sprintf("已选 %d / %d", count, len(m.localItems)))).Muted()
	})
	ui.Divider(c)
	ui.Text(c, L("选择本地镜像（可多选）")).Muted()
	ui.Scroll(c).Grow(1).Gap(4).Children(func() {
		for _, d := range m.localItems {
			ref := store.Ref(d)
			selected := t.refs[ref]
			btn := ui.ButtonBase(c.Key("transfer-"+ref), ref).FillWidth().Height(40).Radius(7).PadX(12).Disabled(busy).Hover(ui.Look{}.Background(c.Theme().Hover))
			if selected {
				btn.Background(c.Theme().Accent)
			}
			btn.Children(func() {
				ui.Row(c).Fill().Items(ui.Center).Gap(12).Children(func() {
					transferCheckmark(c, selected)
					ui.Text(c, ref).Grow(1).Ellipsis().EllipsisTooltip(true)
				})
			})
			if btn.Clicked() {
				t.refs[ref] = !selected
			}
		}
		if len(m.localItems) == 0 {
			ui.Text(c, L("尚无本地镜像，请先拉取或导入。")).Muted()
		}
	})
	if t.status != "" {
		ui.Paragraph(c, L(t.status), 3)
	}
}
func (t *transferPage) modal(c ui.C, m *model) {
	if !t.modalOpen {
		return
	}
	busy := m.localBusy || m.browser.busy || m.dialogs.pending
	count := len(t.selected(m))
	if t.modalKind == "export" {
		ui.Modal(c, &t.modalOpen, L("导出镜像"), ui.ModalSpec{Width: 620, Height: 530, NoClose: busy}, func() {
			modalForm(c, func() {
				ui.Text(c, L(fmt.Sprintf("已选择 %d 个镜像，每个镜像独立打包。", count))).Muted()
				modalSection(c, "归档设置")
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					modalLabel(c, "归档格式", "")
					ui.Select(c, &t.format, []store.ArchiveFormat{store.DockerArchive, store.OCIArchive}, func(f store.ArchiveFormat) string {
						if f == store.OCIArchive {
							return L("OCI Archive（多架构）")
						}
						return L("Docker Archive（单架构）")
					}).FillWidth().Height(modalFieldHeight).Disabled(busy)
				})
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					modalLabel(c, "输出文件格式", "")
					ui.Select(c, &t.extension, []string{".tar", ".tar.gz"}, func(s string) string { return s }).FillWidth().Height(modalFieldHeight).Disabled(busy)
				})
				modalSection(c, "保存目录")
				ui.Row(c).Gap(12).Items(ui.End).Children(func() {
					ui.Column(c).Grow(1).Children(func() {
						modalInput(c, "保存目录", &t.outputDir, "请选择目录", busy, "文件名：名称_Tag.后缀（命名空间 / 替换为 _）；不覆盖已有文件。")
					})
					if ui.Button(c.Key("export-directory"), L("选择目录")).Height(modalFieldHeight).Outline().Disabled(busy).Clicked() {
						m.dialogs.chooseDirectory(c, app.OpenDirectoryOptions{Title: "选择镜像导出目录"}, &t.outputDir, &t.status)
					}
				})
				modalStatus(c, t.status)
			})
		}, func() {
			if ui.Button(c.Key("export-cancel"), L("取消")).Outline().Disabled(busy).Clicked() {
				t.modalOpen = false
			}
			if ui.Button(c.Key("export-confirm"), L("确认导出")).Disabled(busy || count == 0 || strings.TrimSpace(t.outputDir) == "").Clicked() {
				t.run(m, "export")
			}
		})
	} else if t.modalKind == "push" {
		ui.Modal(c, &t.modalOpen, L("上传镜像"), ui.ModalSpec{Width: 640, Height: 550, NoClose: busy}, func() {
			modalForm(c, func() {
				ui.Text(c, L(fmt.Sprintf("已选择 %d 个镜像，保留源镜像名称和 Tag。", count))).Muted()
				modalSection(c, "目标仓库")
				choices := append([]database.Registry{{Name: "请选择目标仓库"}}, m.registries...)
				old := t.target
				valid := false
				for _, r := range choices {
					if r == t.target {
						valid = true
						break
					}
				}
				if !valid {
					t.target = choices[0]
				}
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					modalLabel(c, "目标仓库", "未填写临时凭据时使用目标仓库已保存凭据；同名不同 Digest 不覆盖。")
					ui.Select(c, &t.target, choices, func(r database.Registry) string {
						if r.ID == 0 {
							return L("请选择目标仓库")
						}
						return r.Name
					}).FillWidth().Height(modalFieldHeight).Disabled(busy)
				})
				if old != t.target {
					t.username = ""
					t.password.SetText("")
					t.anonymous = false
				}
				ui.Checkbox(c, &t.anonymous, L("匿名上传")).Disabled(busy)
				modalSection(c, "临时鉴权设置（可选）")
				ui.Row(c).Gap(12).Children(func() {
					ui.Column(c).Grow(1).Children(func() {
						modalInput(c, "临时用户名", &t.username, "留空使用已保存凭据", busy || t.anonymous, "")
					})
					ui.Column(c).Grow(1).Gap(6).Children(func() {
						modalLabel(c, "临时密码 / Token", "")
						ui.TextField(c, &t.password, L("临时密码 / Token"), L("")).FillWidth().Height(modalFieldHeight).ReadOnly(busy || t.anonymous)
					})
				})
				modalStatus(c, t.status)
			})
		}, func() {
			if ui.Button(c.Key("push-cancel"), L("取消")).Outline().Disabled(busy).Clicked() {
				t.modalOpen = false
			}
			if ui.Button(c.Key("push-confirm"), L("确认上传")).Disabled(busy || count == 0 || t.target.ID == 0).Clicked() {
				t.run(m, "push")
			}
		})
		if !t.modalOpen {
			t.username = ""
			t.password.SetText("")
		}
	}
}
