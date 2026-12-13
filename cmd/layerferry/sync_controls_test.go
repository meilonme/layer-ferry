package main

import (
	"layerferry/internal/brand"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"layerferry/internal/syncer"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestSyncControls(t *testing.T) {
	db, err := database.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, r := range []database.Registry{{Name: "Source", Address: "https://source.example.invalid", Provider: registry.ProviderV2}, {Name: "Target", Address: "https://target.example.invalid", Provider: registry.ProviderV2}} {
		if err = db.AddConfig(r); err != nil {
			t.Fatal(err)
		}
	}
	var inv app.Invalidator
	m := &model{page: "镜像同步", store: db, invalidator: &inv}
	m.refresh()
	s := &m.syncPage
	theme := darkAppearance()
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme})
	sess, err := headless.Open(ui.Configure(page, app.Config{Title: "Sync", Width: 1280, Height: 850, Invalidator: &inv}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	click := func(label string) {
		t.Helper()
		if err := sess.ClickLabel(label); err != nil {
			t.Fatal(err)
		}
	}
	frame := func() {
		t.Helper()
		if err := sess.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	if s.mode != syncer.Direct || s.policy != syncer.Report {
		t.Fatal("wrong defaults")
	}
	click("本地中转")
	if s.mode != syncer.Local {
		t.Fatal("local mode not selected")
	}
	click("跳过冲突")
	if s.policy != syncer.Skip {
		t.Fatal("skip not selected")
	}
	click("允许覆盖")
	if s.policy != syncer.Overwrite {
		t.Fatal("overwrite not selected")
	}
	click("流式直传")
	if s.mode != syncer.Direct {
		t.Fatal("direct mode not selected")
	}
	click("报告冲突")
	if s.policy != syncer.Report {
		t.Fatal("report not selected")
	}
	// Segmented choices must remain disabled during a running operation.
	m.localBusy = true
	frame()
	disabled := 0
	for _, h := range sess.Driver().Snapshot().Hits {
		if h.IsLabel {
			continue
		}
		switch h.Label {
		case "流式直传", "本地中转", "报告冲突", "跳过冲突", "允许覆盖":
			if !h.Disabled {
				t.Fatalf("busy segment enabled: %s", h.Label)
			}
			disabled++
			if h.Label == "允许覆盖" || h.Label == "本地中转" {
				b := h.Bounds
				if err = sess.Driver().Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
					t.Fatal(err)
				}
				frame()
			}
		}
	}
	if disabled != 5 || s.mode != syncer.Direct || s.policy != syncer.Report {
		t.Fatal("busy segmented choices changed")
	}
	m.localBusy = false
	frame()
	// Both warehouse selectors and credential switches must be distinct.
	var dropdowns, switches []struct{ x, y float32 }
	for _, h := range sess.Driver().Snapshot().Hits {
		b := h.Bounds
		if h.Value == "请选择仓库" && !h.IsLabel {
			dropdowns = append(dropdowns, struct{ x, y float32 }{b.X + b.Width/2, b.Y + b.Height/2})
		}
		if h.Label == "使用保存凭据" && !h.IsLabel {
			switches = append(switches, struct{ x, y float32 }{b.X + b.Width/2, b.Y + b.Height/2})
		}
	}
	if len(dropdowns) != 2 || len(switches) != 2 {

		t.Fatalf("dropdowns=%d switches=%d", len(dropdowns), len(switches))
	}
	if err = sess.Driver().Click(dropdowns[0].x, dropdowns[0].y); err != nil {
		t.Fatal(err)
	}
	if err = sess.Advance(350 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	click("Source · https://source.example.invalid")
	frame()
	if s.source.Name != "Source" || s.target.ID != 0 {
		t.Fatal("source selector failed")
	}
	if err = sess.Driver().Click(dropdowns[1].x, dropdowns[1].y); err != nil {
		t.Fatal(err)
	}
	if err = sess.Advance(350 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	click("Target · https://target.example.invalid")
	frame()
	if s.target.Name != "Target" {
		t.Fatal("target selector failed")
	}
	if err = sess.Driver().Click(switches[0].x, switches[0].y); err != nil {
		t.Fatal(err)
	}
	frame()
	if s.sourceSaved || !s.targetSaved {
		t.Fatal("source authentication switch affected wrong side")
	}
	if err = sess.Driver().Click(switches[1].x, switches[1].y); err != nil {
		t.Fatal(err)
	}
	frame()
	if s.sourceSaved || s.targetSaved {
		t.Fatal("target authentication switch failed")
	}
	s.selection = "library/nginx:latest"
	if len(s.mappings) != 1 || len(s.config().PrefixMappings) != 0 {
		t.Fatal("default blank mapping missing or included in config")
	}
	// Removing the last row must leave a fresh blank editor, not a mapping.
	originalID := s.mappings[0].ID
	click("删除前缀映射")
	frame()
	if len(s.mappings) != 1 || s.mappings[0].ID == originalID || len(s.config().PrefixMappings) != 0 {
		t.Fatal("last mapping was not replaced with a blank row")
	}
	s.mappings[0].Source, s.mappings[0].Target = "  ", "\t"
	click("保存")
	frame()
	s.selectProfile(m, "")
	frame()
	if len(s.mappings) != 1 || s.mappings[0].Source != "" || s.mappings[0].Target != "" || len(s.config().PrefixMappings) != 0 {
		t.Fatal("blank mapping persisted instead of being ignored")
	}
	click("添加")
	frame()
	click("添加")
	frame()
	if len(s.mappings) != 3 {
		t.Fatal("add mapping failed")
	}
	s.mappings[0].Source = "library"
	s.mappings[0].Target = "mirror"
	s.mappings[1].Source = "project"
	s.mappings[1].Target = "backup"
	frame()
	var deletes []struct{ x, y float32 }
	for _, h := range sess.Driver().Snapshot().Hits {
		if h.Label == "删除前缀映射" && !h.IsLabel {
			b := h.Bounds
			deletes = append(deletes, struct{ x, y float32 }{b.X + b.Width/2, b.Y + b.Height/2})
		}
	}
	if len(deletes) != 3 {
		t.Fatalf("delete buttons %d", len(deletes))
	}
	if err = sess.Driver().Click(deletes[2].x, deletes[2].y); err != nil {
		t.Fatal(err)
	}
	frame()
	if len(s.mappings) != 2 {
		t.Fatal("remove failed")
	}
	click("保存")
	frame()
	raw, err := db.Setting(temporarySyncKey)
	if err != nil || raw == "" {
		t.Fatal("temporary not persisted", err)
	}
	cfg := s.config()
	click("另存为")
	if err = sess.Advance(350 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	s.saveAsName = "multi"
	frame()
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = os.MkdirAll(out, 0700); err != nil {
			t.Fatal(err)
		}
		if err = bilingualScreenshot(sess, m, filepath.Join(out, "sync-save-as.png")); err != nil {
			t.Fatal(err)
		}
	}
	click("确认")
	frame()
	if s.saveAsOpen || s.profileName != "multi" || len(s.profiles) != 1 {
		t.Fatal("save as failed", s.saveAsStatus)
	}
	s.mappings = nil
	s.sourceSaved = true
	s.selectProfile(m, "")
	frame()
	if !s.config().Equal(cfg) || s.sourceSaved || s.targetSaved {
		t.Fatal("temporary restore failed")
	}
	if s.status != "" {
		t.Fatalf("temporary template load should be silent: %q", s.status)
	}
	// Actual dropdown selection loads the named profile immediately.
	for _, h := range sess.Driver().Snapshot().Hits {
		if h.Value == "临时模板" && !h.IsLabel {
			b := h.Bounds
			if err = sess.Driver().Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if err = sess.Advance(350 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	click("multi")
	frame()
	frame()
	if s.profileName != "multi" || !s.config().Equal(cfg) {
		t.Fatal("dropdown load failed")
	}
	if s.status != "" {
		t.Fatalf("saved template load should be silent: %q", s.status)
	}
	s.saveAsName = "multi"
	s.saveAs(m)
	if !strings.Contains(s.saveAsStatus, "重复") {
		t.Fatal("duplicate template accepted")
	}
	s.saveAsStatus = ""
	s.plan = &syncer.Plan{Config: cfg}
	s.planSource = s.source
	s.planTarget = s.target
	s.planSrcAnon = true
	s.planDstAnon = true
	if !s.validPlan(m) {
		t.Fatal("preview should be valid")
	}
	s.addMapping(syncer.PrefixMapping{Source: "  ", Target: "\t"})
	if !s.validPlan(m) {
		t.Fatal("blank mapping invalidated plan")
	}
	s.mappings = s.mappings[:len(s.mappings)-1]
	s.mappings[1].Target = "extra"
	if s.validPlan(m) {
		t.Fatal("changed prefix accepted existing plan")
	}
	s.mappings[1].Target = "backup"
	s.plan.Entries = []syncer.Entry{{SourceRepo: "library/nginx", SourceTag: "latest", TargetRepo: "mirror/nginx", TargetTag: "latest", Action: "copy"}}
	s.previewOpen = true
	frame()
	if err = sess.Advance(350 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	click("关闭")
	frame()
	if s.previewOpen {
		t.Fatal("preview did not close")
	}
	s.plan = nil
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = os.MkdirAll(out, 0700); err != nil {
			t.Fatal(err)
		}
		frame()
		if err = sess.Advance(350 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		if err = bilingualScreenshot(sess, m, filepath.Join(out, "sync.png")); err != nil {
			t.Fatal(err)
		}
	}
}
