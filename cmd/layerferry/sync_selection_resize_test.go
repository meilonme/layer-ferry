package main

import (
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
)

func TestSyncSelectionResizeAndHelp(t *testing.T) {
	db, err := database.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var inv app.Invalidator
	m := &model{page: "镜像同步", store: db, invalidator: &inv, language: languageChinese}
	s := &m.syncPage
	theme := darkAppearance()
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme})
	sess, err := headless.Open(ui.Configure(page, app.Config{Width: 1280, Height: 850, Invalidator: &inv}), nil, headless.Options{Scale: 1})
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
		if err := sess.Advance(700 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	s.selection = "library/nginx:latest\nproject/backend:v1"
	frame()
	cfg := s.config()
	find := func(label string) (x, y, height float32) {
		t.Helper()
		for _, h := range sess.Driver().Snapshot().Hits {
			if h.Label == label && !h.IsLabel {
				b := h.Bounds
				return b.X + b.Width/2, b.Y + b.Height/2, b.Height
			}
		}
		t.Fatalf("missing control %s", label)
		return
	}
	drag := func(delta float32) {
		t.Helper()
		x, y, _ := find("拖动调整镜像列表高度")
		if err := sess.Press(x, y); err != nil {
			t.Fatal(err)
		}
		if err := sess.Move(x, y+delta); err != nil {
			t.Fatal(err)
		}
		if err := sess.Release(x, y+delta); err != nil {
			t.Fatal(err)
		}
		frame()
	}
	_, _, initial := find("镜像列表（每行一项）")
	drag(100)
	if s.selectionResize.height() != 192 {
		t.Fatalf("height after drag: %v", s.selectionResize.height())
	}
	_, _, expanded := find("镜像列表（每行一项）")
	if expanded-initial < 90 {
		t.Fatalf("textarea did not grow: %v -> %v", initial, expanded)
	}
	if !cfg.Equal(s.config()) {
		t.Fatal("resizing changed sync configuration")
	}
	drag(-200)
	if s.selectionResize.height() != syncSelectionMinHeight {
		t.Fatalf("minimum: %v", s.selectionResize.height())
	}
	drag(600)
	if s.selectionResize.height() != syncSelectionMaxHeight {
		t.Fatalf("maximum: %v", s.selectionResize.height())
	}
	s.selectionResize.setHeight(syncSelectionDefaultHeight)
	frame()
	checkHelp := func(want string) {
		t.Helper()
		for _, l := range sess.Driver().Snapshot().Labels {
			if l.Layer != ui.TooltipLayer && strings.Contains(l.Value, want) {
				t.Fatal("inline prefix help visible")
			}
		}
		x, y, _ := find(want)
		if err := sess.Move(x, y); err != nil {
			t.Fatal(err)
		}
		advance()
		var tip strings.Builder
		for _, l := range sess.Driver().Snapshot().Labels {
			if l.Layer == ui.TooltipLayer {
				tip.WriteString(l.Value)
			}
		}
		normalize := func(x string) string { return strings.Join(strings.Fields(x), "") }
		if !strings.Contains(normalize(tip.String()), normalize(want)) {
			t.Fatalf("missing prefix tooltip: %q", tip.String())
		}
	}
	checkHelp(prefixMappingHelp)
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = os.MkdirAll(out, 0700); err != nil {
			t.Fatal(err)
		}
		if err = sess.Screenshot(filepath.Join(out, "sync-prefix-tooltip-zh.png")); err != nil {
			t.Fatal(err)
		}
	}
	if err = sess.Move(100, 90); err != nil {
		t.Fatal(err)
	}
	advance()
	m.language = languageEnglish
	frame()
	if err = sess.Expect("text", "Sync rule template"); err != nil {
		t.Fatal(err)
	}
	checkHelp(L(prefixMappingHelp))
}
