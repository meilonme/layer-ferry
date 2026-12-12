package registry

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestBearerRealmCredentialFence(t *testing.T) {
	var received atomic.Int32
	token := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		w.Write([]byte(`{"token":"synthetic"}`))
	}))
	defer token.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", fmt.Sprintf("Bearer realm=%q,service=%q", token.URL+"/token", "test"))
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, Credentials{Username: "synthetic", Password: "synthetic"})
	if err != nil {
		t.Fatal(err)
	}
	c.transport = originTransport{base: srv.Client().Transport, host: c.target.RegistryStr(), scheme: "https"}
	if _, err = c.Tags(context.Background(), "demo"); err == nil {
		t.Fatal("untrusted realm accepted")
	}
	if received.Load() != 0 {
		t.Fatal("external realm received request")
	}
}
func TestSameOriginBearerStillWorks(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			u, p, ok := r.BasicAuth()
			if !ok || u != "test" || p != "synthetic" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"token":"synthetic"}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer synthetic" {
			w.Header().Set("WWW-Authenticate", fmt.Sprintf("Bearer realm=%q,service=%q", srv.URL+"/token", "test"))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/v2/demo/tags/list" {
			w.Write([]byte(`{"name":"demo","tags":["v1"]}`))
			return
		}
		w.Write([]byte("{}"))
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, Credentials{Username: "test", Password: "synthetic"})
	if err != nil {
		t.Fatal(err)
	}
	c.transport = originTransport{base: srv.Client().Transport, host: c.target.RegistryStr(), scheme: "https"}
	tags, err := c.Tags(context.Background(), "demo")
	if err != nil || len(tags) != 1 || tags[0] != "v1" {
		t.Fatalf("%v %v", tags, err)
	}
}
func TestOriginCredentialFence(t *testing.T) {
	for _, tc := range []struct {
		origin, target, auth, content string
		ok                            bool
	}{
		{"registry.example.com", "https://registry.example.com:443/token", "Basic fake", "", true},
		{"registry.example.com", "https://registry.example.com:8443/token", "Basic fake", "", false},
		{"registry.example.com", "https://other.example.com/token", "Basic fake", "", false},
		{"registry.example.com", "https://other.example.com/token", "", "application/x-www-form-urlencoded", false},
		{"registry.example.com", "https://other.example.com/blob", "", "", true},
		{"registry.example.com", "https://registry.example.com.evil.invalid/token", "Bearer fake", "", false},
		{"registry.example.com", "https://auth.docker.io/token", "Basic fake", "", false},
		{"registry-1.docker.io", "https://auth.docker.io/token", "Basic fake", "", true},
		{"registry-1.docker.io", "https://auth.docker.io:8443/token", "Basic fake", "", false},
		{"registry.example.com", "https://user:pass@registry.example.com/token", "", "", false},
		{"registry.example.com", "http://registry.example.com/token", "Basic fake", "", false},
	} {
		t.Run(tc.target+" "+tc.origin, func(t *testing.T) {
			called := false
			tr := originTransport{base: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				called = true
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
			}), host: tc.origin, scheme: "https"}
			req, err := http.NewRequest("GET", tc.target, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", tc.auth)
			req.Header.Set("Content-Type", tc.content)
			resp, err := tr.RoundTrip(req)
			if resp != nil {
				resp.Body.Close()
			}
			if called != tc.ok || (err == nil) != tc.ok {
				t.Fatalf("called=%v err=%v", called, err)
			}
		})
	}
}
