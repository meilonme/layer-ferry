package main

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/brand"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrowserColumnLayout(t *testing.T) {
	db, err := database.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var inv app.Invalidator
	theme := darkAppearance()
	m := &model{page: "远程镜像", store: db, invalidator: &inv, language: languageChinese}
	m.browser = newMountedBrowser(database.Registry{Name: "Demo registry", Address: "https://registry.example.invalid", Provider: registry.ProviderV2})
	b := &m.browser
	longRepo := "project/" + strings.Repeat("a", 180)
	longTag := "linux-" + strings.Repeat("b", 118)
	b.repos = []string{"library/nginx", longRepo, "project/backend"}
	b.tags = []string{"latest", longTag, "12.6.3-base-ubuntu22.04-amd64"}
	b.repo = b.repos[0]
	b.tag = b.tags[0]
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme, EllipsisTooltips: true})
	sess, err := headless.Open(ui.Configure(page, app.Config{Width: 1280, Height: 850, Invalidator: &inv}), nil, headless.Options{Scale: 1.5})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	bounds := func(label string) gfx.Rect {
		t.Helper()
		for _, h := range sess.Driver().Snapshot().Hits {
			if h.Label == label && !h.IsLabel {
				return h.Bounds
			}
		}
		t.Fatalf("missing row: %q", label)
		return gfx.Rect{}
	}
	for _, size := range [][2]int{{1080, 720}, {1280, 850}, {1600, 900}} {
		if err = sess.Resize(size[0], size[1]); err != nil {
			t.Fatal(err)
		}
		for _, lang := range []languageMode{languageChinese, languageEnglish} {
			m.language = lang
			if err = sess.Frame(); err != nil {
				t.Fatal(err)
			}
			left, right := bounds(b.repos[0]), bounds(b.tags[0])
			if ratio := left.Width / (left.Width + right.Width); ratio < 0.599 || ratio > 0.601 {
				t.Fatalf("column width ratio: %v", ratio)
			}
			if gap := right.X - left.X - left.Width; gap < 11.5 || gap > 12.5 {
				t.Fatalf("column gap: %v", gap)
			}
			for _, group := range [][]string{b.repos, b.tags} {
				first := bounds(group[0])
				for _, value := range group {
					row := bounds(value)
					if row.X != first.X || row.Width != first.Width {
						t.Fatalf("row width changed by text length: %+v vs %+v", row, first)
					}
				}
				found := false
				for _, label := range sess.Driver().Snapshot().Labels {
					if label.Value == group[0] {
						found = true
						if dx := label.Bounds.X - first.X; dx < 10 || dx > 14 {
							t.Fatalf("text not left aligned: %v", dx)
						}
					}
				}
				if !found {
					t.Fatalf("missing text: %s", group[0])
				}
			}
		}
	}
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = os.MkdirAll(out, 0700); err != nil {
			t.Fatal(err)
		}
		if err = sess.Resize(1280, 850); err != nil {
			t.Fatal(err)
		}
		if err = bilingualScreenshot(sess, m, filepath.Join(out, "remote-long-tags.png")); err != nil {
			t.Fatal(err)
		}
	}
}
