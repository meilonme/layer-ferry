package registry

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestHarborCatalog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2.0/repositories" {
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("page") != "1" {
			t.Errorf("unexpected page")
		}
		json.NewEncoder(w).Encode([]map[string]string{{"name": "test/nginx"}, {"name": "test/redis"}, {"name": "test/nginx"}})
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.BrowseCatalog(context.Background(), CatalogOptions{Provider: ProviderHarbor}, Credentials{})
	if err != nil || !reflect.DeepEqual(got, []string{"test/nginx", "test/redis"}) {
		t.Fatalf("%v %v", got, err)
	}
}
func TestNexusCatalog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/service/rest/v1/search" || r.URL.Query().Get("repository") != "docker-hosted" {
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
			return
		}
		switch r.URL.Query().Get("continuationToken") {
		case "":
			w.Write([]byte(`{"items":[{"name":"library/nginx","format":"docker"},{"name":"library/nginx","format":"docker"}],"continuationToken":"abc"}`))
		case "abc":
			w.Write([]byte(`{"items":[{"name":"library/redis","format":"docker"}],"continuationToken":null}`))
		default:
			t.Error("unexpected continuation")
		}
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.BrowseCatalog(context.Background(), CatalogOptions{Provider: ProviderNexus, Namespace: "docker-hosted"}, Credentials{})
	if err != nil || !reflect.DeepEqual(got, []string{"library/nginx", "library/redis"}) {
		t.Fatalf("%v %v", got, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestHubCatalog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/namespaces/library/repositories" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("registry credential leaked")
		}
		if r.URL.Query().Get("name") != "ngin" {
			t.Error("missing server-side name filter")
		}
		if r.URL.Query().Get("page") == "1" {
			w.Write([]byte(`{"results":[{"name":"nginx","namespace":"library"}],"next":"https://hub.docker.com/v2/namespaces/library/repositories?page=2&page_size=30&name=ngin"}`))
		} else {
			w.Write([]byte(`{"results":[{"name":"redis","namespace":"library"}],"next":null}`))
		}
	}))
	defer srv.Close()
	c, err := NewClient("https://registry-1.docker.io", Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	c.base = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "hub.docker.com" {
			t.Fatalf("unexpected host: %s", r.URL.Host)
		}
		req := r.Clone(r.Context())
		req.URL.Scheme = "http"
		req.URL.Host = srv.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	got, err := c.BrowseCatalog(context.Background(), CatalogOptions{Provider: ProviderHub, Namespace: "library", NameFilter: "ngin"}, Credentials{Username: "user", Password: "secret"})
	if err != nil || !reflect.DeepEqual(got, []string{"library/nginx", "library/redis"}) {
		t.Fatalf("%v %v", got, err)
	}
}
func TestHubRejectsCrossOriginNext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"results":[],"next":"https://untrusted.invalid/anything"}`))
	}))
	defer srv.Close()
	c, err := NewClient("https://registry-1.docker.io", Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	c.base = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "hub.docker.com" {
			t.Fatalf("unexpected host: %s", r.URL.Host)
		}
		req := r.Clone(r.Context())
		req.URL.Scheme = "http"
		req.URL.Host = srv.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	if _, err = c.BrowseCatalog(context.Background(), CatalogOptions{Provider: ProviderHub, Namespace: "library"}, Credentials{}); err == nil {
		t.Fatal("cross-origin next URL accepted")
	}
}
func TestCustomCA(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("{}")) }))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Probe(context.Background(), srv.URL); err == nil {
		t.Fatal("untrusted cert accepted")
	}
	if _, err := ProbeWithOptions(context.Background(), srv.URL, ClientOptions{CAFile: path}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewClientWithOptions(srv.URL, Credentials{}, ClientOptions{CAFile: path}); err == nil {
		t.Fatal("invalid CA accepted")
	}
}
func TestProviderRejectsCredentialLeak(t *testing.T) {
	c, err := NewClient("https://registry.example.com", Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.BrowseCatalog(context.Background(), CatalogOptions{Provider: ProviderNexus, Namespace: "docker", APIAddress: "https://other.example.com"}, Credentials{Username: "user", Password: "secret"})
	if err == nil {
		t.Fatal("cross-host credentials accepted")
	}
}
