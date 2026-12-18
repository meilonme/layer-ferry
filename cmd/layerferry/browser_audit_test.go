package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/database"
	"layerferry/internal/registry"
)

func openTestBrowserSession(t *testing.T, m *model, inv *app.Invalidator) *headless.Session {
	t.Helper()
	theme := darkAppearance()
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme, EllipsisTooltips: true})
	sess, err := headless.Open(ui.Configure(page, app.Config{Title: "Browser Audit", Width: 1280, Height: 850, Invalidator: inv}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if m.browser.cancel != nil {
			m.browser.cancel()
		}
		sess.Close()
	})
	return sess
}

func waitBrowser(t *testing.T, sess *headless.Session, done func() bool) {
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
			t.Fatal("timeout waiting for browser state")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestBrowserPaginationErrorDoesNotLoop(t *testing.T) {
	var page2Calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/":
			w.WriteHeader(http.StatusOK)
		case "/v2/_catalog":
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("last") == "" {
				w.Header().Set("Link", `</v2/_catalog?last=team/a&n=30>; rel="next"`)
				_, _ = w.Write([]byte(`{"repositories":["team/a"]}`))
				return
			}
			page2Calls.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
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
	if err = db.AddConfig(database.Registry{Name: "Failing paged", Address: srv.URL, Provider: registry.ProviderV2}); err != nil {
		t.Fatal(err)
	}
	var inv app.Invalidator
	m := &model{page: "远程镜像", store: db, invalidator: &inv, language: languageChinese}
	m.refresh()
	m.browser = newMountedBrowser(m.registries[0])
	sess := openTestBrowserSession(t, m, &inv)

	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = sess.ClickLabel("查询镜像"); err != nil {
		t.Fatal(err)
	}
	waitBrowser(t, sess, func() bool { return !m.browser.busy && page2Calls.Load() >= 1 && m.browser.result != "" })
	for range 15 {
		if err = sess.Frame(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := page2Calls.Load(); got != 1 {
		t.Fatalf("pagination error looped: page2 called %d times, want 1", got)
	}
	if !m.browser.repoDone {
		t.Fatal("expected repoDone=true after pagination error")
	}
}

func TestBrowserExactSearchIncludedInReposAndOffPageTagPullable(t *testing.T) {
	cfgBytes := []byte(`{"architecture":"amd64","os":"linux","rootfs":{"type":"layers","diff_ids":[]}}`)
	cfgHash := v1.Hash{Algorithm: "sha256", Hex: fmt.Sprintf("%x", sha256.Sum256(cfgBytes))}
	manifest, err := json.Marshal(v1.Manifest{
		SchemaVersion: 2,
		MediaType:     types.OCIManifestSchema1,
		Config: v1.Descriptor{
			MediaType: types.OCIConfigJSON,
			Size:      int64(len(cfgBytes)),
			Digest:    cfgHash,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	manifestDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(manifest))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/":
			w.WriteHeader(http.StatusOK)
		case "/v2/_catalog":
			http.NotFound(w, r)
		case "/v2/team/private/tags/list":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"name":"team/private","tags":["v1","v2"]}`))
		case "/v2/team/private/manifests/v99":
			w.Header().Set("Content-Type", string(types.OCIManifestSchema1))
			w.Header().Set("Docker-Content-Digest", manifestDigest)
			_, _ = w.Write(manifest)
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
	if err = db.AddConfig(database.Registry{Name: "No catalog", Address: srv.URL, Provider: registry.ProviderV2}); err != nil {
		t.Fatal(err)
	}
	var inv app.Invalidator
	m := &model{page: "远程镜像", store: db, invalidator: &inv, language: languageChinese}
	m.refresh()
	m.browser = newMountedBrowser(m.registries[0])
	sess := openTestBrowserSession(t, m, &inv)

	// Exact off-page tag lookup should include repo in list and enable pull/copy.
	m.browser.keyword = "team/private:v99"
	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = sess.ClickLabel("查询镜像"); err != nil {
		t.Fatal(err)
	}
	waitBrowser(t, sess, func() bool { return !m.browser.busy })
	b := &m.browser
	if b.result != "" || !containsString(b.repos, "team/private") || b.repo != "team/private" || b.tag != "v99" || !b.canPull() {
		t.Fatalf("unexpected off-page tag search state: repos=%v repo=%q tag=%q canPull=%v result=%q", b.repos, b.repo, b.tag, b.canPull(), b.result)
	}

	// Ambiguous tag prefix should not trigger a spurious 404 manifest fetch.
	m.browser.keyword = "team/private:v"
	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = sess.ClickLabel("查询镜像"); err != nil {
		t.Fatal(err)
	}
	waitBrowser(t, sess, func() bool { return !m.browser.busy })
	if b.result != "" || len(b.tags) != 2 || b.tag != "" {
		t.Fatalf("unexpected tag prefix search state: tags=%v tag=%q result=%q", b.tags, b.tag, b.result)
	}
}

func TestBrowserLoadMoreTagsAppliesTagFilter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/":
			w.WriteHeader(http.StatusOK)
		case "/v2/_catalog":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"repositories":["team/app"]}`))
		case "/v2/team/app/tags/list":
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("last") == "" {
				w.Header().Set("Link", `</v2/team/app/tags/list?last=1.0&n=30>; rel="next"`)
				_, _ = w.Write([]byte(`{"name":"team/app","tags":["1.0-alpine","1.0"]}`))
				return
			}
			_, _ = w.Write([]byte(`{"name":"team/app","tags":["2.0-alpine","2.0-debian"]}`))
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
	if err = db.AddConfig(database.Registry{Name: "Tag filter", Address: srv.URL, Provider: registry.ProviderV2}); err != nil {
		t.Fatal(err)
	}
	var inv app.Invalidator
	m := &model{page: "远程镜像", store: db, invalidator: &inv, language: languageChinese}
	m.refresh()
	m.browser = newMountedBrowser(m.registries[0])
	sess := openTestBrowserSession(t, m, &inv)

	m.browser.keyword = "team/app:alpine"
	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = sess.ClickLabel("查询镜像"); err != nil {
		t.Fatal(err)
	}
	waitBrowser(t, sess, func() bool { return !m.browser.busy && m.browser.tagDone })
	if len(m.browser.tags) != 2 || !containsString(m.browser.tags, "1.0-alpine") || !containsString(m.browser.tags, "2.0-alpine") {
		t.Fatalf("loadMoreTags leaked unfiltered tags: %v", m.browser.tags)
	}
}

func TestBrowserUnmountedConfigChangeClearsRepoPager(t *testing.T) {
	var page2Calls atomic.Int32
	page1 := make([]string, 30)
	for i := range page1 {
		page1[i] = fmt.Sprintf("team/app-%02d", i)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/":
			w.WriteHeader(http.StatusOK)
		case "/v2/_catalog":
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("last") == "" {
				w.Header().Set("Link", `</v2/_catalog?last=team/app-29&n=30>; rel="next"`)
				_ = json.NewEncoder(w).Encode(map[string]any{"repositories": page1})
				return
			}
			page2Calls.Add(1)
			_, _ = w.Write([]byte(`{"repositories":["team/app-30"]}`))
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
	var inv app.Invalidator
	m := &model{page: "远程镜像", store: db, invalidator: &inv, language: languageChinese}
	m.browser = browser{address: srv.URL, lastAddress: srv.URL, provider: registry.ProviderV2, showConnection: true}
	sess := openTestBrowserSession(t, m, &inv)

	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = sess.ClickLabel("查询镜像"); err != nil {
		t.Fatal(err)
	}
	waitBrowser(t, sess, func() bool { return !m.browser.busy && len(m.browser.repos) == 30 })

	// Simulate editing provider/namespace via connection panel (before != after).
	m.browser.provider = registry.ProviderHarbor
	if err = sess.Frame(); err != nil {
		t.Fatal(err)
	}
	// Trigger a second config edit through field state change by modifying username while connection panel is open:
	// First verify direct field edit via UI snapshot doesn't trigger stale pager.
	m.browser.username = "new-user"
	for range 10 {
		if err = sess.Frame(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if page2Calls.Load() != 0 {
		t.Fatalf("stale repoPager fetched page 2 after config edit: calls=%d", page2Calls.Load())
	}
}
