package main

import (
	"context"
	"fmt"
	"layerferry/internal/brand"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"layerferry/internal/store"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	testregistry "github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestRemoteBrowserFlow(t *testing.T) {
	srv := httptest.NewServer(testregistry.New())
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	im, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := im.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	cfg = cfg.DeepCopy()
	cfg.OS = "linux"
	cfg.Architecture = "amd64"
	amd, err := mutate.ConfigFile(im, cfg)
	if err != nil {
		t.Fatal(err)
	}
	cfg = cfg.DeepCopy()
	cfg.Architecture = "arm64"
	arm, err := mutate.ConfigFile(im, cfg)
	if err != nil {
		t.Fatal(err)
	}
	idx := mutate.AppendManifests(empty.Index,
		mutate.IndexAddendum{Add: amd, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "amd64"}}},
		mutate.IndexAddendum{Add: arm, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm64"}}})
	tag := func(ref string) name.Tag {
		t.Helper()
		r, e := name.NewTag(host+"/"+ref, name.Insecure)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	if err = remote.WriteIndex(tag("team/nginx:1.31"), idx); err != nil {
		t.Fatal(err)
	}
	if err = remote.WriteIndex(tag("team/nginx:1.31-alpine"), idx); err != nil {
		t.Fatal(err)
	}
	if err = remote.Write(tag("team/nginx:1.30"), amd); err != nil {
		t.Fatal(err)
	}
	if err = remote.Write(tag("team/nginx-exporter:latest"), amd); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	db, err := database.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	images, err := store.OpenWithLimits(filepath.Join(dir, "images"), store.Limits{MaxStorageBytes: 64 << 20, MaxPullBytes: 32 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer images.Close()
	if err = db.AddConfig(database.Registry{Name: "Demo registry", Address: srv.URL, Provider: registry.ProviderV2}); err != nil {
		t.Fatal(err)
	}
	var inv app.Invalidator
	m := &model{page: "远程镜像", store: db, images: images, invalidator: &inv}
	m.refresh()
	m.browser = browser{address: "https://registry-1.docker.io", username: "previous", provider: registry.ProviderHub}
	m.browser.password.SetText("synthetic-previous-secret")
	m.browser.password.Secure = true
	theme := darkAppearance()
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme, EllipsisTooltips: true})
	sess, err := headless.Open(ui.Configure(page, app.Config{Title: "Remote Browser", Width: 1280, Height: 850, Invalidator: &inv}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	defer func() {
		if m.browser.cancel != nil {
			m.browser.cancel()
		}
		m.tasks.CancelAll()
		m.tasks.Wait()
	}()
	wait := func(done func() bool) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for {
			if err := sess.Frame(); err != nil {
				t.Fatal(err)
			}
			if done() {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("timeout: %s", m.browser.result)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	m.browser.keyword = host + "/team/nginx:1.31"
	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = sess.ClickLabel("查询镜像"); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return !m.browser.busy })
	b := &m.browser
	if b.address != srv.URL || !b.mounted || b.username != "" || b.password.Text() != "" {
		t.Fatal("mount switch/credential isolation failed")
	}
	root, _ := idx.Digest()
	if b.repo != "team/nginx" || b.tag != "1.31" || len(b.repos) != 2 || len(b.tags) != 2 || b.detail.Digest != root.String() || !b.canPull() {
		t.Fatalf("search state: %s %s %s %s", b.repo, b.tag, b.detail.Digest, b.result)
	}
	if b.selectedReference() != host+"/team/nginx:1.31" {
		t.Fatal("incorrect selected reference")
	}
	// Repository selection updates the tag list silently on success.
	if err = sess.ClickLabel("team/nginx"); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return !b.busy })
	if b.result != "" || len(b.tags) != 2 || b.tag != "1.31" {
		t.Fatalf("repository selection: tags=%v status=%q", b.tags, b.result)
	}
	if err = sess.ClickLabel("复制"); err != nil {
		t.Fatal(err)
	}
	if got := sess.Driver().Clipboard(); got != b.selectedReference() {
		t.Fatalf("clipboard %q", got)
	}
	if err = sess.ClickLabel("1.31-alpine"); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return !b.busy })
	if b.tag != "1.31-alpine" || b.detail.Digest != root.String() {
		t.Fatal("tag selection did not load details")
	}
	if b.result != "" {
		t.Fatalf("unexpected detail success message: %s", b.result)
	}
	var searchX, searchWidth, pathX, pathWidth float64
	var foundSearch, foundPath bool
	for _, hit := range sess.Driver().Snapshot().Hits {
		if hit.IsLabel {
			continue
		}
		switch hit.Label {
		case "镜像搜索":
			foundSearch = true
			searchX = float64(hit.Bounds.X)
			searchWidth = float64(hit.Bounds.Width)
		case "当前选择镜像":
			foundPath = true
			pathX = float64(hit.Bounds.X)
			pathWidth = float64(hit.Bounds.Width)
			if !hit.ReadOnly || hit.Value != b.selectedReference() {
				t.Fatalf("path field not read-only or wrong value: %+v", hit)
			}
		}
	}
	if !foundSearch || !foundPath || searchX != pathX || searchWidth != pathWidth {
		t.Fatalf("fields misaligned: %v %v / %v %v", searchX, searchWidth, pathX, pathWidth)
	}
	headerFound := false
	for _, label := range sess.Driver().Snapshot().Labels {
		if label.Value == "Demo registry · Docker Registry V2 · "+srv.URL {
			headerFound = true
		}
		if label.Value == srv.URL {
			t.Fatal("duplicate standalone registry address")
		}
		if label.Value == "镜像详情" || label.Value == "匿名访问" || strings.Contains(label.Value, "当前账号：") || label.Value == "镜像详情已加载" {
			t.Fatalf("obsolete label %s", label.Value)
		}
	}
	if !headerFound {
		t.Fatal("single-line registry header missing")
	}
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = os.MkdirAll(out, 0700); err != nil {
			t.Fatal(err)
		}
		if err = bilingualScreenshot(sess, m, filepath.Join(out, "remote-images.png")); err != nil {
			t.Fatal(err)
		}
	}
	if err = sess.ClickLabel("拉取到本地"); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return m.tasks.ActiveCount() == 0 && len(m.localItems) == 1 })
	local := m.localItems[0]
	if store.Ref(local) != host+"/team/nginx:1.31-alpine" || local.Digest != root {
		t.Fatalf("local reference %s digest %s", store.Ref(local), local.Digest)
	}
	d, err := images.Details(context.Background(), store.Ref(local))
	if err != nil || len(d.Platforms) != 2 {
		t.Fatalf("full platform pull %+v %v", d, err)
	}
	b.keyword = fmt.Sprintf("unmounted.invalid/team/nginx:1.31")
	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = sess.ClickLabel("查询镜像"); err != nil {
		t.Fatal(err)
	}
	if b.busy || b.canPull() || !strings.Contains(b.result, "未匹配") {
		t.Fatalf("unknown address accepted: %s", b.result)
	}
}
