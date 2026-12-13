package main

import (
	"context"
	"layerferry/internal/brand"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"layerferry/internal/syncer"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	testregistry "github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestSyncPreviewConfirmation(t *testing.T) {
	ctx := context.Background()
	a := httptest.NewServer(testregistry.New())
	defer a.Close()
	b := httptest.NewServer(testregistry.New())
	defer b.Close()
	im, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"library/nginx:v1", "project/backend:v2"} {
		tag, e := name.NewTag(strings.TrimPrefix(a.URL, "http://")+"/"+ref, name.Insecure)
		if e != nil {
			t.Fatal(e)
		}
		if e = remote.Write(tag, im); e != nil {
			t.Fatal(e)
		}
	}
	db, err := database.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, r := range []database.Registry{{Name: "Source", Address: a.URL, Provider: registry.ProviderV2}, {Name: "Target", Address: b.URL, Provider: registry.ProviderV2}} {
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
	sess, err := headless.Open(ui.Configure(page, app.Config{Width: 1280, Height: 850, Invalidator: &inv}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	defer func() { m.tasks.CancelAll(); m.tasks.Wait() }()
	for _, r := range m.registries {
		if r.Name == "Source" {
			s.source = r
		} else {
			s.target = r
		}
	}
	s.selection = "library/nginx:v1\nproject/backend:v2"
	s.mappings = nil
	s.addMapping(syncer.PrefixMapping{Source: "library", Target: "mirror"})
	s.addMapping(syncer.PrefixMapping{Source: "project", Target: "backup"})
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
	wait := func() {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			frame()
			if !m.localBusy && m.tasks.ActiveCount() == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("timeout", s.status)
			}
			time.Sleep(10 * time.Millisecond)
		}
		frame()
	}
	advance := func() {
		t.Helper()
		if err := sess.Advance(350 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	frame()
	click("预览同步计划")
	wait()
	advance()
	if !s.previewOpen || !s.validPlan(m) || len(s.plan.Entries) != 2 {
		t.Fatalf("preview failed: %s", s.status)
	}
	dest, err := registry.NewClient(b.URL, registry.Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range s.plan.Entries {
		if _, exists, e2 := dest.Inspect(ctx, e.TargetRepo, e.TargetTag); e2 != nil || exists {
			t.Fatal("preview wrote target", e2)
		}
	}
	if s.plan.Entries[0].TargetRepo != "mirror/nginx" || s.plan.Entries[1].TargetRepo != "backup/backend" {
		t.Fatal("cross product mapping")
	}
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = os.MkdirAll(out, 0700); err != nil {
			t.Fatal(err)
		}
		if err = bilingualScreenshot(sess, m, filepath.Join(out, "sync-plan.png")); err != nil {
			t.Fatal(err)
		}
	}
	click("关闭")
	advance()
	if s.previewOpen {
		t.Fatal("preview not closed")
	}
	click("预览同步计划")
	wait()
	advance()
	click("确认执行")
	wait()
	advance()
	if s.previewOpen || len(s.results) != 2 {
		t.Fatalf("execution failed: %s", s.status)
	}
	for _, r := range s.results {
		if r.Status != "copied" {
			t.Fatalf("%+v", r)
		}
		if got, exists, e := dest.Inspect(ctx, r.Entry.TargetRepo, r.Entry.TargetTag); e != nil || !exists || got != r.Entry.Digest {
			t.Fatalf("target %s %v", got, e)
		}
	}
	for _, ref := range []string{"backup/nginx", "mirror/backend"} {
		for _, tag := range []string{"v1", "v2"} {
			if _, exists, e := dest.Inspect(ctx, ref, tag); e != nil || exists {
				t.Fatal("unexpected cross mapping", ref, tag, e)
			}
		}
	}
	click("查看执行结果")
	advance()
	if !s.resultOpen {
		t.Fatal("results missing")
	}
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = bilingualScreenshot(sess, m, filepath.Join(out, "sync-results.png")); err != nil {
			t.Fatal(err)
		}
	}
	click("关闭")
	advance()
}
