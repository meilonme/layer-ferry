package main

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/brand"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"layerferry/internal/store"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Render the real Windows layout with only synthetic sample data.
func TestAppearancePreview(t *testing.T) {
	out := brand.Env("PREVIEW_DIR")
	if out == "" {
		t.Skip("opt-in screenshots")
	}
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
	for _, r := range []database.Registry{
		{Name: "Docker Hub", Address: "https://registry-1.docker.io", Provider: registry.ProviderHub, Namespace: "library"},
		{Name: "Nexus (private)", Address: "https://nexus.example.invalid:5000", Provider: registry.ProviderNexus, Namespace: "docker-hosted"},
		{Name: "Harbor", Address: "https://harbor.example.invalid", Provider: registry.ProviderHarbor},
	} {
		if err = db.AddConfig(r); err != nil {
			t.Fatal(err)
		}
	}
	var inv app.Invalidator
	m := &model{page: "远程仓库", store: db, images: images, invalidator: &inv, status: "就绪"}
	m.refresh()
	theme := darkAppearance()
	m.themePalette = &theme
	m.themeMode = themeDark
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme, EllipsisTooltips: true})
	sess, err := headless.Open(ui.Configure(page, app.Config{Title: "LayerFerry Preview", Width: 1280, Height: 850, Invalidator: &inv}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	if err = os.MkdirAll(out, 0700); err != nil {
		t.Fatal(err)
	}
	if err = bilingualScreenshot(sess, m, filepath.Join(out, "registry.png")); err != nil {
		t.Fatal(err)
	}
	if err = sess.ClickLabel("添加仓库"); err != nil {
		t.Fatal(err)
	}
	if !m.editor.open {
		t.Fatal("modal missing")
	}
	m.editor.config = database.Registry{Name: "Public registry", Address: "https://registry-1.docker.io", Provider: registry.ProviderHub, Namespace: "library"}
	m.editor.auth = authToken
	m.editor.user = "example-user"
	m.editor.password.SetText("synthetic-token")
	m.editor.testRepo = "library/nginx"
	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = sess.Advance(350 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err = sess.Expect("text", "身份认证与测试链接"); err != nil {
		t.Fatal(err)
	}
	if err = bilingualScreenshot(sess, m, filepath.Join(out, "registry-editor.png")); err != nil {
		t.Fatal(err)
	}
	if err = m.setAppearance(themeLight); err != nil {
		t.Fatal(err)
	}
	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = sess.Advance(350 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err = bilingualScreenshot(sess, m, filepath.Join(out, "registry-editor-light.png")); err != nil {
		t.Fatal(err)
	}
	m.editor.open = false
	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = sess.Advance(350 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err = bilingualScreenshot(sess, m, filepath.Join(out, "registry-light.png")); err != nil {
		t.Fatal(err)
	}
	m.page = "设置"
	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = bilingualScreenshot(sess, m, filepath.Join(out, "settings-light.png")); err != nil {
		t.Fatal(err)
	}
}
