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
	"layerferry/internal/applog"
	"layerferry/internal/brand"
	"layerferry/internal/database"
	"layerferry/internal/store"
)

func TestGroupedSettingsGUI(t *testing.T) {
	dir := t.TempDir()
	db, err := database.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	images, err := store.Open(filepath.Join(dir, "images"))
	if err != nil {
		t.Fatal(err)
	}
	defer images.Close()
	log, err := applog.Open(filepath.Join(dir, "logs"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	log.Logger.Info("settings-test-marker")
	var inv app.Invalidator
	theme := darkAppearance()
	m := &model{page: "设置", store: db, images: images, appLog: log, language: languageEnglish, themeMode: themeDark, themePalette: &theme, invalidator: &inv}
	m.dataDir = dir
	m.imageDir = filepath.Join(dir, "images")
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme, EllipsisTooltips: true})
	sess, err := headless.Open(ui.Configure(page, app.Config{Width: 1080, Height: 720, Invalidator: &inv}), nil, headless.Options{Scale: 1})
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
	scroll := func(delta float32) {
		t.Helper()
		if err := sess.Scroll(gfx.ScrollEvent{X: 500, Y: 480, DeltaY: delta, Precise: true}); err != nil {
			t.Fatal(err)
		}
		if err := sess.Advance(350 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		frame()
	}
	shot := func(name string) {
		t.Helper()
		if out := brand.Env("SETTINGS_PREVIEW_DIR"); out != "" {
			if err := os.MkdirAll(out, 0700); err != nil {
				t.Fatal(err)
			}
			if err := sess.Screenshot(filepath.Join(out, name+".png")); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Preserve navigation labels and avoid overflow at the minimum window size.
	for _, h := range sess.Driver().Snapshot().Hits {
		if h.Label == "Synchronization" && !h.IsLabel && h.Bounds.Width < 160 {
			t.Fatalf("settings compressed navigation: %+v", h.Bounds)
		}
	}
	shot("settings-minimum-en")
	// Resize for action testing and use synthetic paths only.
	if err = sess.Resize(1280, 900); err != nil {
		t.Fatal(err)
	}
	frame()
	target := t.TempDir()
	m.dialogs.directory = func(app.OpenDirectoryOptions) (string, error) { return target, nil }
	click("Choose folder")
	frame()
	if m.imageDirInput != target {
		t.Fatal("directory selection lost")
	}
	click("Save directory")
	frame()
	if got, err := db.Setting("image_dir"); err != nil || got != target {
		t.Fatal(got, err)
	}
	if m.imageDir == target {
		t.Fatal("active storage changed before restart")
	}
	click("Reset path")
	frame()
	if m.imageDirInput != "" {
		t.Fatal("reset failed")
	}
	click("Save directory")
	frame()
	if got, err := db.Setting("image_dir"); err != nil || got != "" {
		t.Fatal(got, err)
	}
	m.resourceEditor.storage = "250"
	m.resourceEditor.pull = "40"
	m.resourceEditor.free = "3"
	m.resourceEditor.idle = "90"
	frame()
	scroll(500)
	shot("settings-protection-en")
	click("Save limits")
	frame()
	saved, err := loadResourceSettings(db)
	if err != nil || saved.Storage.MaxStorageBytes != 250*store.GiB || saved.IdleSeconds != 90 {
		t.Fatal(saved, err)
	}
	click("Reset limits")
	frame()
	if m.resourceEditor.storage != "100" || m.resourceEditor.idle != "60" {
		t.Fatal("resource reset failed")
	}
	if got, err := loadResourceSettings(db); err != nil || got != saved {
		t.Fatal("reset persisted without save", err)
	}
	scroll(900)
	shot("settings-logs-en")
	click("Refresh logs")
	frame()
	if !strings.Contains(m.logText, "settings-test-marker") {
		t.Fatal("log refresh failed")
	}
}
