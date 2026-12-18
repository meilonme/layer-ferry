package registry

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/random"
	testregistry "github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

func TestV2PagerBlocksCrossOriginLinkAndLoop(t *testing.T) {
	t.Run("cross-origin", func(t *testing.T) {
		var evilHits atomic.Int32
		evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			evilHits.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		defer evil.Close()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v2/":
				w.WriteHeader(http.StatusOK)
			case "/v2/_catalog":
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Link", fmt.Sprintf(`<%s/steal>; rel="next"`, evil.URL))
				_, _ = w.Write([]byte(`{"repositories":["team/a"]}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()
		c, err := NewClient(srv.URL, Credentials{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Catalog(context.Background()); err == nil || !strings.Contains(err.Error(), "origin") {
			t.Fatalf("expected cross-origin rejection, got %v", err)
		}
		if evilHits.Load() != 0 {
			t.Fatalf("SSRF request reached evil server: %d", evilHits.Load())
		}
	})

	t.Run("self-loop", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v2/":
				w.WriteHeader(http.StatusOK)
			case "/v2/_catalog":
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Link", `</v2/_catalog?n=30>; rel="next"`)
				_, _ = w.Write([]byte(`{"repositories":["team/a"]}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()
		c, err := NewClient(srv.URL, Credentials{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Catalog(context.Background()); err == nil || !strings.Contains(err.Error(), "重复") {
			t.Fatalf("expected duplicate link error, got %v", err)
		}
	})

	t.Run("ignores-prev-rel", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v2/":
				w.WriteHeader(http.StatusOK)
			case "/v2/_catalog":
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Link", `</v2/_catalog?last=prev&n=30>; rel="prev"`)
				_, _ = w.Write([]byte(`{"repositories":["team/a"]}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()
		c, err := NewClient(srv.URL, Credentials{})
		if err != nil {
			t.Fatal(err)
		}
		repos, err := c.Catalog(context.Background())
		if err != nil || len(repos) != 1 || repos[0] != "team/a" {
			t.Fatalf("unexpected result: repos=%v err=%v", repos, err)
		}
	})
}

func TestV2PagerTransientErrorPreservesRetry(t *testing.T) {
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
			if page2Calls.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_, _ = w.Write([]byte(`{"repositories":["team/b"]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	pager, err := c.NewCatalogPagerWithLimits(context.Background(), CatalogOptions{Provider: ProviderV2}, Credentials{}, PagerLimits{})
	if err != nil {
		t.Fatal(err)
	}
	p1, err := pager.Next(context.Background())
	if err != nil || p1.Done || len(p1.Repositories) != 1 || p1.Repositories[0] != "team/a" {
		t.Fatalf("page 1: %+v %v", p1, err)
	}
	if _, err := pager.Next(context.Background()); err == nil {
		t.Fatal("expected transient 503 error on page 2")
	}
	p2, err := pager.Next(context.Background())
	if err != nil || !p2.Done || len(p2.Repositories) != 1 || p2.Repositories[0] != "team/b" {
		t.Fatalf("retry page 2 failed: %+v %v", p2, err)
	}
}

func TestHarborPagerStopsOnDuplicatePage(t *testing.T) {
	var calls atomic.Int32
	rows := make([]map[string]string, BrowsePageSize)
	for i := range rows {
		rows[i] = map[string]string{"name": fmt.Sprintf("proj/app-%02d", i)}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2.0/repositories" {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(rows)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	repos, err := c.BrowseCatalog(context.Background(), CatalogOptions{Provider: ProviderHarbor, APIAddress: srv.URL}, Credentials{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repos) != BrowsePageSize || calls.Load() != 2 {
		t.Fatalf("expected 30 repos in 2 calls, got %d repos in %d calls", len(repos), calls.Load())
	}
}

func TestManifestRejectsSchema1SignedSpoof(t *testing.T) {
	body := []byte(`{"schemaVersion":1,"name":"team/app","tag":"latest","signatures":[]}`)
	fakeDigest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("completely-different-manifest")))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/":
			w.WriteHeader(http.StatusOK)
		case "/v2/team/app/manifests/latest", "/v2/team/app/manifests/" + fakeDigest:
			w.Header().Set("Content-Type", string(types.DockerManifestSchema1Signed))
			w.Header().Set("Docker-Content-Digest", fakeDigest)
			_, _ = w.Write(body)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Manifest(context.Background(), "team/app", "latest"); err == nil {
		t.Fatal("Client.Manifest accepted Schema1Signed manifest")
	}
	src, err := c.ImageSource("team/app")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := src.Manifest(context.Background(), fakeDigest); err == nil {
		t.Fatal("ImageSource.Manifest accepted spoofed Schema1Signed digest")
	}
}

func TestCopyToRejectsExternalLayerURLs(t *testing.T) {
	var evilHits atomic.Int32
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		evilHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer evil.Close()

	cfgBytes := []byte(`{"architecture":"amd64","os":"linux","rootfs":{"type":"layers","diff_ids":[]}}`)
	cfgHash := v1.Hash{Algorithm: "sha256", Hex: fmt.Sprintf("%x", sha256.Sum256(cfgBytes))}
	layerHash := v1.Hash{Algorithm: "sha256", Hex: fmt.Sprintf("%x", sha256.Sum256([]byte("layer")))}
	manifest := v1.Manifest{
		SchemaVersion: 2,
		MediaType:     types.OCIManifestSchema1,
		Config: v1.Descriptor{
			MediaType: types.OCIConfigJSON,
			Size:      int64(len(cfgBytes)),
			Digest:    cfgHash,
		},
		Layers: []v1.Descriptor{{
			MediaType: types.OCILayer,
			Size:      5,
			Digest:    layerHash,
			URLs:      []string{evil.URL + "/ssrf"},
		}},
	}
	rawManifest, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	manifestDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(rawManifest))

	srcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/":
			w.WriteHeader(http.StatusOK)
		case "/v2/team/app/manifests/" + manifestDigest:
			w.Header().Set("Content-Type", string(types.OCIManifestSchema1))
			w.Header().Set("Docker-Content-Digest", manifestDigest)
			_, _ = w.Write(rawManifest)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srcSrv.Close()
	dstSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/" {
			w.WriteHeader(http.StatusOK)
			return
		}
		http.NotFound(w, r)
	}))
	defer dstSrv.Close()

	srcClient, err := NewClient(srcSrv.URL, Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	dstClient, err := NewClient(dstSrv.URL, Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	src, err := srcClient.ImageSource("team/app")
	if err != nil {
		t.Fatal(err)
	}
	target, err := dstClient.PushTarget("team/app", "v1", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := src.CopyTo(context.Background(), manifestDigest, target, nil); err == nil || !strings.Contains(err.Error(), "外部 URL") {
		t.Fatalf("expected external URL rejection, got %v", err)
	}
	if evilHits.Load() != 0 {
		t.Fatalf("external layer URL was fetched: %d", evilHits.Load())
	}
}

func TestPushTargetOverwriteDoesNotReplayOn500(t *testing.T) {
	im1, err := random.Image(512, 1)
	if err != nil {
		t.Fatal(err)
	}
	im2, err := random.Image(512, 1)
	if err != nil {
		t.Fatal(err)
	}
	inner := testregistry.New()
	var failPut atomic.Bool
	var manifestPuts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failPut.Load() && r.Method == http.MethodPut && r.URL.Path == "/v2/team/app/manifests/latest" {
			manifestPuts.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		inner.ServeHTTP(w, r)
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	seed, err := c.PushTarget("team/app", "latest", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.PushImage(context.Background(), im1, nil); err != nil {
		t.Fatal(err)
	}
	prev, err := im1.Digest()
	if err != nil {
		t.Fatal(err)
	}
	failPut.Store(true)
	target, err := c.PushTarget("team/app", "latest", true)
	if err != nil {
		t.Fatal(err)
	}
	target.RequirePrevious(prev.String())
	if err := target.PushImage(context.Background(), im2, nil); err == nil {
		t.Fatal("expected 500 failure")
	}
	if got := manifestPuts.Load(); got != 1 {
		t.Fatalf("overwrite PUT replayed %d times, want 1", got)
	}
}
