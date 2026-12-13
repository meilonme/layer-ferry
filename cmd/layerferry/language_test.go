package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/brand"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"layerferry/internal/task"
)

func TestLanguageMessages(t *testing.T) {
	old := renderLanguage
	defer func() { renderLanguage = old }()
	cases := []struct{ source, want string }{
		{"远程仓库", "Registries"},
		{"Tags（3）", "Tags (3)"},
		{"已保存镜像：2", "Saved images: 2"},
		{"预计可回收3个Blob、2个残留临时文件，1.25MiB", "Estimated reclaimable: 3 blobs, 2 leftover temporary files, 1.25 MiB"},
		{"找到 1 个镜像；目录不可用，已直接查询镜像 · 2 个匹配 Tag", "Found 1 repositories; catalog unavailable, used direct lookup · 2 matching tags"},
		{"已完成 2/2 项导入，新增 3 个引用", "Imported 2/2 archives, added 3 references"},
		{"Tag 查询失败: 网络响应体读取超时：长时间未收到数据", "Tag lookup failed: Response read timed out: no data received"},
		{"镜像存储容量达到上限：当前 1.00 GiB，本次还需 2.00 GiB，上限 2.00 GiB", "Image storage limit reached: current 1.00 GiB, required 2.00 GiB, limit 2.00 GiB"},
		{"已保存为新模板：设置", "Saved as new template: 设置"},
		{"元数据目录：D:\\设置", "Metadata directory: D:\\设置"},
		{"确认执行（允许覆盖）", "Confirm overwrite"},
		{"旧版多前缀已按顺序配对，原多目标展开规则不再使用，请检查每行映射；模板中的仓库已移除，请重新选择", "Legacy prefixes paired by position. Review each mapping. A registry in the template was removed. Select it again."},
		{"模板中的仓库已移除，请重新选择", "A registry in the template was removed. Select it again."},
		{"unknown diagnostic", "unknown diagnostic"},
	}
	for _, c := range cases {
		renderLanguage = languageEnglish
		if got := L(c.source); got != c.want {
			t.Errorf("%q -> %q, want %q", c.source, got, c.want)
		}
		renderLanguage = languageChinese
		if got := L(c.source); got != c.source {
			t.Errorf("Chinese changed: %q", got)
		}
	}
}

func TestLanguageGUI(t *testing.T) {
	dir := t.TempDir()
	db, err := database.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lang, err := loadLanguage(db)
	if err != nil || lang != languageEnglish {
		t.Fatal(lang, err)
	}
	if err = db.AddConfig(database.Registry{Name: "Demo registry", Address: "https://registry.example.invalid", Provider: registry.ProviderV2}); err != nil {
		t.Fatal(err)
	}
	var inv app.Invalidator
	m := &model{page: "远程仓库", store: db, invalidator: &inv, language: lang, status: "就绪"}
	m.refresh()
	theme := darkAppearance()
	m.themePalette = &theme
	m.themeMode = themeDark
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme, EllipsisTooltips: true})
	sess, err := headless.Open(ui.Configure(page, app.Config{Title: "LayerFerry language test", Width: 1280, Height: 900, Invalidator: &inv}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	frame := func() {
		t.Helper()
		if err := sess.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	click := func(label string) {
		t.Helper()
		if err := sess.ClickLabel(label); err != nil {
			t.Fatal(err)
		}
	}
	advance := func() {
		t.Helper()
		if err := sess.Advance(350 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	show := func(label string) {
		t.Helper()
		if err := sess.Expect("text", label); err != nil {
			t.Fatal(err)
		}
	}
	shot := func(name string) {
		t.Helper()
		if out := brand.Env("LANGUAGE_PREVIEW_DIR"); out != "" {
			if err := os.MkdirAll(out, 0700); err != nil {
				t.Fatal(err)
			}
			if err := sess.Screenshot(filepath.Join(out, name+".png")); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Existing history must be relocalized, without modifying its stored messages.
	id, ctx, ready, err := m.tasks.Enqueue(context.Background(), "pull", "demo/image:v1", task.LaneCAS)
	if err != nil {
		t.Fatal(err)
	}
	if err = task.WaitTurn(ctx, ready); err != nil {
		t.Fatal(err)
	}
	m.tasks.Finish(id, nil, "已保存 demo/image:v1 · sha256:example")
	show("Registries")
	shot("registry-en")
	click("Add registry")
	advance()
	show("Authentication and connection test")
	shot("registry-editor-en")
	click("Cancel")
	advance()
	for _, name := range []string{"Remote images", "Local images", "Image transfer", "Synchronization", "Tasks", "Settings"} {
		click(name)
		frame()
		show(name)
		shot(strings.ReplaceAll(strings.ToLower(name), " ", "-") + "-en")
	}
	m.syncPage.selection = "library/nginx:latest"
	m.browser.keyword = "nginx:latest"
	// Click the actual language dropdown and its Chinese option.
	for _, h := range sess.Driver().Snapshot().Hits {
		if !h.IsLabel && h.Value == "English" {
			b := h.Bounds
			if err = sess.Driver().Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	advance()
	click("简体中文")
	frame()
	frame()
	if m.language != languageChinese {
		t.Fatalf("language selector failed: %s", m.language)
	}
	show("设置")
	shot("settings-zh")
	if got, err := loadLanguage(db); err != nil || got != languageChinese {
		t.Fatal(got, err)
	}
	click("任务中心")
	frame()
	show("已保存 demo/image:v1 · sha256:example")
	click("远程镜像")
	frame()
	if m.browser.keyword != "nginx:latest" {
		t.Fatal("search changed")
	}
	click("镜像同步")
	frame()
	if m.syncPage.selection != "library/nginx:latest" {
		t.Fatal("sync selection changed")
	}
	click("设置")
	frame()
	for _, h := range sess.Driver().Snapshot().Hits {
		if !h.IsLabel && h.Value == "简体中文" {
			b := h.Bounds
			if err = sess.Driver().Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	advance()
	click("English")
	frame()
	frame()
	if m.language != languageEnglish {
		t.Fatal("switch back failed")
	}
	show("Settings")
	click("Tasks")
	frame()
	show("Saved demo/image:v1 · sha256:example")
	if got, err := loadLanguage(db); err != nil || got != languageEnglish {
		t.Fatal(got, err)
	}
	if err = m.setLanguage("invalid"); err == nil {
		t.Fatal("invalid language accepted")
	}
	if m.tasks.Snapshot()[0].Message != "已保存 demo/image:v1 · sha256:example" {
		t.Fatal("history modified")
	}
	fmt.Println("English and Chinese GUI language switching passed")
}
