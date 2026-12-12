package main

import (
	"fmt"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/database"
	"layerferry/internal/store"
	"path/filepath"
	"strings"
	"testing"
)

func TestNavigation(t *testing.T) {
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
	var inv app.Invalidator
	m := &model{page: "远程仓库", store: db, images: images, invalidator: &inv}
	page := ui.NewPage(ui.PageConfig{View: m.view})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Title: "LayerFerry Test", Width: 1100, Height: 850, Invalidator: &inv}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	click := func(name string) {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if hit.Label == name && !hit.IsLabel {
				b := hit.Bounds
				if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("control %q not found", name)
	}
	shows := func(want string) bool {
		for _, l := range driver.Snapshot().Labels {
			if strings.Contains(l.Value, want) {
				return true
			}
		}
		return false
	}
	click("添加仓库")
	if !m.editor.open || !shows("身份认证") {
		t.Fatal("registry editor missing")
	}
	m.editor.config.Name = "Test registry"
	m.editor.config.Address = "http://localhost:5000"
	click("保存仓库")
	if m.editor.open || len(m.registries) != 1 {
		t.Fatalf("registry save failed: %s", m.editor.status)
	}
	id := m.registries[0].ID
	click(fmt.Sprintf("编辑 #%d", id))
	if !m.editor.open || m.editor.config.Name != "Test registry" {
		t.Fatal("registry edit missing")
	}
	click("取消")
	if m.editor.open {
		t.Fatal("registry dialog did not close")
	}
	click(fmt.Sprintf("移除 #%d", id))
	if !m.removeOpen {
		t.Fatal("remove confirmation missing")
	}
	click("取消移除")
	if len(m.registries) != 1 || m.removeOpen {
		t.Fatal("cancel remove failed")
	}
	click("本地镜像")
	if m.page != "本地镜像" || !shows("已保存镜像") {
		t.Fatal("local page did not render")
	}
	click("镜像传输")
	if m.page != "镜像传输" || !shows("选择本地镜像") {
		t.Fatal("export page missing")
	}
	for _, hit := range driver.Snapshot().Hits {
		if (hit.Label == "导出镜像" || hit.Label == "上传镜像") && !hit.Disabled {
			t.Fatal("action enabled without selection")
		}
	}
	m.dialogs.open = func(app.OpenFileOptions) ([]string, error) { return nil, app.ErrCanceled }
	click("导入镜像")
	if m.transfer.modalOpen || m.tasks.ActiveCount() != 0 {
		t.Fatal("cancelled import opened modal or enqueued work")
	}
	click("镜像同步")
	if m.page != "镜像同步" || !shows("源仓库") {
		t.Fatal("sync page did not render")
	}
	click("任务中心")
	if m.page != "任务中心" || !shows("任务历史") {
		t.Fatal("task page did not render")
	}
	click("设置")
	if m.page != "设置" || !shows("当前镜像目录") {
		t.Fatal("settings page did not render")
	}
	click("远程镜像")
	if m.page != "远程镜像" {
		t.Fatal("browser page not selected")
	}
	var searchFound, pathFound bool
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "镜像搜索" && !hit.IsLabel {
			searchFound = true
		}
		if hit.Label == "当前选择镜像" && !hit.IsLabel && hit.ReadOnly {
			pathFound = true
		}
	}
	if !searchFound || !pathFound {
		t.Fatal("search or read-only path missing")
	}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "查询 Tag" || hit.Label == "查看详情" || hit.Label == "加入拉取队列" {
			t.Fatal("obsolete control " + hit.Label)
		}
	}
	m.submitBrowserPull(&m.browser)
	if !strings.Contains(m.browser.result, "请先选择") {
		t.Fatal("empty pull accepted")
	}
}
