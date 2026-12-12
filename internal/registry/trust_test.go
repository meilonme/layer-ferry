package registry

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestTrustedOrigin(t *testing.T) {
	var calls atomic.Int32
	token := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "demo" || p != "synthetic" {
			w.WriteHeader(401)
			return
		}
		calls.Add(1)
		w.Write([]byte(`{"token":"synthetic"}`))
	}))
	defer token.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic" {
			w.Header().Set("WWW-Authenticate", fmt.Sprintf("Bearer realm=%q,service=%q", token.URL+"/token", "test"))
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(`{"name":"demo","tags":["v1"]}`))
	}))
	defer srv.Close()
	c, err := NewClientWithOptions(srv.URL, Credentials{Username: "demo", Password: "synthetic"}, ClientOptions{TrustedOrigins: token.URL})
	if err != nil {
		t.Fatal(err)
	}
	tr := c.transport.(originTransport)
	tr.base = srv.Client().Transport
	c.transport = tr
	tags, err := c.Tags(context.Background(), "demo")
	if err != nil || len(tags) != 1 || calls.Load() == 0 {
		t.Fatalf("%v %v", tags, err)
	}
	for _, bad := range []string{"http://auth.example.com", "https://*.example.com", "https://auth.example.com/path", "https://user:pass@auth.example.com", "https://auth.example.com?x=y"} {
		if _, err := ParseTrustedOrigins(bad); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
