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
)

func TestSyncFormRightGutter(t *testing.T) {
	db, err := database.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var inv app.Invalidator
	m := &model{page: "镜像同步", store: db, invalidator: &inv, language: languageChinese}
	theme := darkAppearance()
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme})
	sess, err := headless.Open(ui.Configure(page, app.Config{Width: 1280, Height: 850, Invalidator: &inv}), nil, headless.Options{Scale: 1.5})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	s := &m.syncPage
	frame := func() {
		t.Helper()
		if err := sess.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	bounds := func(label string) gfx.Rect {
		t.Helper()
		for _, h := range sess.Driver().Snapshot().Hits {
			if h.Label == label && !h.IsLabel {
				return h.Bounds
			}
		}
		t.Fatalf("missing hit: %s", label)
		return gfx.Rect{}
	}
	check := func() {
		t.Helper()
		area := bounds(L("镜像列表（每行一项）"))
		edge := bounds(L("另存为"))
		right := area.X + area.Width
		gap := edge.X + edge.Width - right
		if gap < 12 || gap > 16 {
			t.Fatalf("textarea gutter: %v (field=%+v template button=%+v)", gap, area, edge)
		}
		if area.Width < 400 {
			t.Fatalf("textarea too narrow: %+v", area)
		}
		for _, h := range sess.Driver().Snapshot().Hits {
			if !h.IsLabel && h.Value == L("请选择仓库") && h.Bounds.X > area.X+area.Width/2 {
				if delta := right - h.Bounds.X - h.Bounds.Width; delta < -1 || delta > 1 {
					t.Fatalf("target select not aligned: %v", delta)
				}
			}
		}
		if s.selectionResize.height() == 92 {
			for _, pair := range [][2]string{
				{"移除源前缀（可选）", "移除源前缀"},
				{"添加目标前缀（可选）", "添加目标前缀"},
			} {
				field := bounds(L(pair[1]))
				found := false
				for _, label := range sess.Driver().Snapshot().Labels {
					if label.Value == L(pair[0]) {
						found = true
						if delta := label.Bounds.X - field.X; delta < -0.5 || delta > 0.5 {
							t.Fatalf("prefix heading %s misaligned: %v (label=%+v field=%+v)", pair[0], delta, label.Bounds, field)
						}
					}
				}
				if !found {
					t.Fatalf("missing prefix heading %s", pair[0])
				}
			}
		}
		if s.selectionResize.height() <= 192 {
			handle := bounds(L("拖动调整镜像列表高度"))
			if delta := handle.X + handle.Width - right; delta < -1 || delta > 1 {
				t.Fatalf("resize grip not aligned: %v", delta)
			}
		}
	}
	// Long unbroken repository names and a larger editor must not enlarge
	// the horizontal content extent or cover the page scrollbar.
	s.selection = strings.Repeat("library/"+strings.Repeat("a", 180)+":latest\n", 24)
	for _, size := range [][2]int{{1280, 850}, {1080, 720}, {1600, 900}} {
		if err = sess.Resize(size[0], size[1]); err != nil {
			t.Fatal(err)
		}
		for _, lang := range []languageMode{languageChinese, languageEnglish} {
			m.language = lang
			for _, height := range []float32{92, 192, 480} {
				s.selectionResize.setHeight(height)
				frame()
				check()
			}
		}
	}
	s.selection = ""
	s.selectionResize.setHeight(192)
	m.language = languageChinese
	if err = sess.Resize(1280, 850); err != nil {
		t.Fatal(err)
	}
	frame()
	if err = sess.Move(1234, 430); err != nil {
		t.Fatal(err)
	}
	if err = sess.Advance(350 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = os.MkdirAll(out, 0700); err != nil {
			t.Fatal(err)
		}
		if err = sess.Screenshot(filepath.Join(out, "sync-right-gutter.png")); err != nil {
			t.Fatal(err)
		}
	}
}
