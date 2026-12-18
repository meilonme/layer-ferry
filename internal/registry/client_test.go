package registry

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestCatalogAndTags(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/":
			w.Write([]byte("{}"))
		case "/v2/_catalog":
			if r.URL.Query().Get("last") == "" {
				w.Header().Set("Link", "</v2/_catalog?last=alpha>; rel=\"next\"")
				w.Write([]byte(`{"repositories":["alpha"]}`))
			} else {
				w.Write([]byte(`{"repositories":["beta"]}`))
			}
		case "/v2/alpha/tags/list":
			w.Write([]byte(`{"name":"alpha","tags":["v2","v1"]}`))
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
	if err != nil || !reflect.DeepEqual(repos, []string{"alpha", "beta"}) {
		t.Fatalf("%v %v", repos, err)
	}
	tags, err := c.Tags(context.Background(), "alpha")
	if err != nil || !reflect.DeepEqual(tags, []string{"v1", "v2"}) {
		t.Fatalf("%v %v", tags, err)
	}
	if _, err = NewClient(srv.URL, Credentials{Username: "user", Password: "pass"}); err == nil {
		t.Fatal("HTTP credentials accepted")
	}
}
func TestPagerLimits(t *testing.T) {
	calls := 0
	pager := &CatalogPager{
		limits: PagerLimits{MaxPages: 2, MaxItems: 1},
		next: func(context.Context) (CatalogPage, error) {
			calls++
			return CatalogPage{Repositories: []string{fmt.Sprintf("repo-%d", calls)}, Done: false}, nil
		},
	}
	if _, err := pager.Next(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := pager.Next(context.Background()); err == nil {
		t.Fatal("item limit was not enforced")
	}
	if calls != 2 {
		t.Fatalf("unexpected calls: %d", calls)
	}
}
func TestPagerPageLimit(t *testing.T) {
	calls := 0
	pager := &CatalogPager{
		limits: PagerLimits{MaxPages: 1},
		next: func(context.Context) (CatalogPage, error) {
			calls++
			return CatalogPage{Repositories: []string{"repo"}, Done: false}, nil
		},
	}
	if _, err := pager.Next(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := pager.Next(context.Background()); err == nil {
		t.Fatal("page limit was not enforced")
	}
	if calls != 1 {
		t.Fatalf("unexpected calls: %d", calls)
	}
}
func TestBasicAuthAndManifest(t *testing.T) {
	const raw = `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[]}`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "test" || p != "secret" {
			w.Header().Set("WWW-Authenticate", `Basic realm="registry"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v2/alpha/manifests/latest":
			w.Header().Set("Content-Type", "application/vnd.oci.image.index.v1+json")
			w.Write([]byte(raw))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, Credentials{Username: "test", Password: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	c.transport = originTransport{base: srv.Client().Transport, host: c.target.RegistryStr(), scheme: "https"}
	info, err := c.Manifest(context.Background(), "alpha", "latest")
	if err != nil {
		t.Fatal(err)
	}
	if info.Digest != fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(raw))) || info.Raw != raw {
		t.Fatalf("%+v", info)
	}
}
func TestNoHTTPSDowngrade(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("plaintext registry reached")
		w.Write([]byte("{}"))
	}))
	defer srv.Close()
	c, err := NewClient("https"+srv.URL[4:], Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Catalog(context.Background()); err == nil {
		t.Fatal("HTTPS downgraded")
	}
}
