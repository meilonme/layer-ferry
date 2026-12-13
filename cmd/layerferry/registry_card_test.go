package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/brand"
	"layerferry/internal/database"
	"layerferry/internal/registry"
)

func TestRegistryCardActions(t *testing.T) {
	db, err := database.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, r := range []database.Registry{
		{Name: "Alpha registry", Address: "http://alpha.example.invalid:5000", Provider: registry.ProviderV2},
		{Name: "Beta registry", Address: "http://beta.example.invalid:5000", Provider: registry.ProviderV2},
	} {
		if err = db.AddConfig(r); err != nil {
			t.Fatal(err)
		}
	}
	var inv app.Invalidator
	theme := darkAppearance()
	m := &model{page: "远程仓库", store: db, invalidator: &inv, language: languageChinese}
	m.refresh()
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme})
	sess, err := headless.Open(ui.Configure(page, app.Config{Width: 1280, Height: 850, Invalidator: &inv}), nil, headless.Options{Scale: 1.5})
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
	advance := func() {
		t.Helper()
		if err := sess.Advance(350 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	hits := func(label string) []gfx.Rect {
		t.Helper()
		var out []gfx.Rect
		for _, h := range sess.Driver().Snapshot().Hits {
			if h.Label == L(label) && !h.IsLabel {
				out = append(out, h.Bounds)
			}
		}
		return out
	}
	click := func(label string, index int) {
		t.Helper()
		all := hits(label)
		if len(all) <= index {
			t.Fatalf("missing %s[%d]", label, index)
		}
		b := all[index]
		if err := sess.Driver().Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
			t.Fatal(err)
		}
		advance()
		frame()
	}
	for _, lang := range []languageMode{languageChinese, languageEnglish} {
		m.language = lang
		frame()
		browse, edit, remove := hits("浏览镜像"), hits("编辑"), hits("移除")
		if len(browse) != 2 || len(edit) != 2 || len(remove) != 2 {
			t.Fatalf("card controls: %d %d %d", len(browse), len(edit), len(remove))
		}
		for i := range browse {
			if edit[i].X-browse[i].X-browse[i].Width < 200 || remove[i].X <= edit[i].X || browse[i].Y != edit[i].Y || edit[i].Y != remove[i].Y {
				t.Fatalf("actions not aligned: %v %v %v", browse[i], edit[i], remove[i])
			}
		}
		for _, l := range sess.Driver().Snapshot().Labels {
			if strings.Contains(l.Value, "已挂载仓库") || strings.Contains(l.Value, "Configured registries") {
				t.Fatal("obsolete count visible")
			}
		}
		for _, h := range sess.Driver().Snapshot().Hits {
			for _, label := range []string{"浏览镜像", "编辑", "移除"} {
				if strings.HasPrefix(h.Label, L(label)+" #") {
					t.Fatal("obsolete numbered button")
				}
			}
		}
		// Identical labels must still target the correct registry when clicked.
		click("编辑", 1)
		if !m.editor.open || m.editor.config.ID != m.registries[1].ID {
			t.Fatal("wrong edit target")
		}
		click("取消", 0)
		click("移除", 1)
		if !m.removeOpen || m.removeRegistry.ID != m.registries[1].ID {
			t.Fatal("wrong remove target")
		}
		click("取消移除", 0)
		click("浏览镜像", 1)
		if m.page != "远程镜像" || m.browser.address != m.registries[1].Address {
			t.Fatal("wrong browse target")
		}
		m.page = "远程仓库"
		frame()
		// Filtering does not change the action's identity.
		m.registryFilter = m.registries[1].Name
		frame()
		click("编辑", 0)
		if m.editor.config.ID != m.registries[1].ID {
			t.Fatal("wrong filtered edit target")
		}
		click("取消", 0)
		m.registryFilter = ""
		frame()
		if dir := brand.Env("PREVIEW_DIR"); dir != "" {
			if err = os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err = sess.Screenshot(filepath.Join(dir, "registry-card-"+string(lang)+".png")); err != nil {
				t.Fatal(err)
			}
		}
	}
}
