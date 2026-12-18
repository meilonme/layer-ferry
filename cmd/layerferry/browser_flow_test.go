package main

import (
	"context"
	"encoding/json"
	"fmt"
	"layerferry/internal/brand"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"layerferry/internal/store"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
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
	if b.result != "" {
		t.Fatalf("unexpected copy info message: %q", b.result)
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
	if b.result != "" {
		t.Fatalf("unexpected pull info message: %q", b.result)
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
	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	var listHeaderY, alertY, detailY float32
	var foundListHeader, foundAlert, foundDetail bool
	for _, label := range sess.Driver().Snapshot().Labels {
		switch {
		case strings.HasPrefix(label.Value, "镜像仓库（"):
			foundListHeader, listHeaderY = true, label.Bounds.Y
		case strings.Contains(label.Value, "未匹配"):
			foundAlert, alertY = true, label.Bounds.Y
		case label.Value == "选择镜像及 Tag 后自动加载详情。":
			foundDetail, detailY = true, label.Bounds.Y
		}
	}
	if !foundListHeader || !foundAlert || !foundDetail {
		t.Fatalf("missing layout labels: list=%v alert=%v detail=%v", foundListHeader, foundAlert, foundDetail)
	}
	if !(listHeaderY < alertY && alertY < detailY) {
		t.Fatalf("alert not positioned above details panel: listY=%v alertY=%v detailY=%v", listHeaderY, alertY, detailY)
	}
}

func TestRemoteBrowserPaginationSilent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/":
			w.WriteHeader(http.StatusOK)
		case "/v2/_catalog":
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("last") == "" {
				w.Header().Set("Link", `</v2/_catalog?last=team/app-1&n=2>; rel="next"`)
				_, _ = w.Write([]byte(`{"repositories":["team/app-0","team/app-1"]}`))
				return
			}
			_, _ = w.Write([]byte(`{"repositories":["team/app-2","team/app-3"]}`))
		case "/v2/team/app-0/tags/list":
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("last") == "" {
				w.Header().Set("Link", `</v2/team/app-0/tags/list?last=v1&n=2>; rel="next"`)
				_, _ = w.Write([]byte(`{"name":"team/app-0","tags":["v0","v1"]}`))
				return
			}
			_, _ = w.Write([]byte(`{"name":"team/app-0","tags":["v2","v3"]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	db, err := database.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.AddConfig(database.Registry{Name: "Paged registry", Address: srv.URL, Provider: registry.ProviderV2}); err != nil {
		t.Fatal(err)
	}
	var inv app.Invalidator
	m := &model{page: "远程镜像", store: db, invalidator: &inv, language: languageChinese}
	m.refresh()
	m.browser = newMountedBrowser(m.registries[0])
	theme := darkAppearance()
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme, EllipsisTooltips: true})
	sess, err := headless.Open(ui.Configure(page, app.Config{Title: "Paged Browser", Width: 1280, Height: 850, Invalidator: &inv}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	defer func() {
		if m.browser.cancel != nil {
			m.browser.cancel()
		}
	}()
	assertNoPaginationStatus := func() {
		t.Helper()
		for _, label := range sess.Driver().Snapshot().Labels {
			if strings.Contains(label.Value, "滚动加载更多") || strings.Contains(label.Value, "已加载 ") || strings.Contains(label.Value, "正在加载更多") || strings.Contains(label.Value, "查询中") {
				t.Fatalf("unexpected transient status label: %q", label.Value)
			}
		}
	}
	wait := func(done func() bool) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for {
			if err := sess.Frame(); err != nil {
				t.Fatal(err)
			}
			assertNoPaginationStatus()
			if done() {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("timeout: repos=%d tags=%d result=%q", len(m.browser.repos), len(m.browser.tags), m.browser.result)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = sess.ClickLabel("查询镜像"); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return !m.browser.busy && m.browser.repoDone && len(m.browser.repos) == 4 })
	if m.browser.result != "" {
		t.Fatalf("unexpected repo pagination status: %q", m.browser.result)
	}
	if err = sess.ClickLabel("team/app-0"); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return !m.browser.busy && m.browser.tagDone && len(m.browser.tags) == 4 })
	if m.browser.result != "" {
		t.Fatalf("unexpected tag pagination status: %q", m.browser.result)
	}
}

func TestRemoteBrowserInitialSearchLoadsSinglePage(t *testing.T) {
	var catalogCalls, tagCalls atomic.Int32
	pageItems := func(prefix string, start, count int) []string {
		out := make([]string, count)
		for i := range count {
			out[i] = fmt.Sprintf("%s-%03d", prefix, start+i)
		}
		return out
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/":
			w.WriteHeader(http.StatusOK)
		case "/v2/_catalog":
			n := catalogCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			if n == 1 {
				w.Header().Set("Link", `</v2/_catalog?last=team/app-029&n=30>; rel="next"`)
				_ = json.NewEncoder(w).Encode(map[string]any{"repositories": pageItems("team/app", 0, 30)})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"repositories": pageItems("team/app", 30, 30)})
		case "/v2/team/app-000/tags/list":
			n := tagCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			if n == 1 {
				w.Header().Set("Link", `</v2/team/app-000/tags/list?last=v-029&n=30>; rel="next"`)
				_ = json.NewEncoder(w).Encode(map[string]any{"name": "team/app-000", "tags": pageItems("v", 0, 30)})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "team/app-000", "tags": pageItems("v", 30, 30)})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	db, err := database.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.AddConfig(database.Registry{Name: "Large registry", Address: srv.URL, Provider: registry.ProviderV2}); err != nil {
		t.Fatal(err)
	}
	var inv app.Invalidator
	m := &model{page: "远程镜像", store: db, invalidator: &inv, language: languageChinese}
	m.refresh()
	m.browser = newMountedBrowser(m.registries[0])
	theme := darkAppearance()
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme, EllipsisTooltips: true})
	sess, err := headless.Open(ui.Configure(page, app.Config{Title: "Single Page Browser", Width: 1280, Height: 850, Invalidator: &inv}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	defer func() {
		if m.browser.cancel != nil {
			m.browser.cancel()
		}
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
				t.Fatalf("timeout: repos=%d tags=%d busy=%v", len(m.browser.repos), len(m.browser.tags), m.browser.busy)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = sess.ClickLabel("查询镜像"); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return !m.browser.busy && len(m.browser.repos) >= 30 })
	for range 10 {
		if err = sess.Frame(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(m.browser.repos) != 30 || m.browser.repoDone || catalogCalls.Load() != 1 {
		t.Fatalf("initial search loaded too many pages: repos=%d done=%v calls=%d", len(m.browser.repos), m.browser.repoDone, catalogCalls.Load())
	}
	if err = sess.ClickLabel("team/app-000"); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return !m.browser.busy && len(m.browser.tags) >= 30 })
	for range 10 {
		if err = sess.Frame(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(m.browser.tags) != 30 || m.browser.tagDone || tagCalls.Load() != 1 {
		t.Fatalf("initial tag load fetched too many pages: tags=%d done=%v calls=%d", len(m.browser.tags), m.browser.tagDone, tagCalls.Load())
	}
}
