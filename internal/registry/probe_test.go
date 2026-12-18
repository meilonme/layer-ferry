package registry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEndpoint(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"example.com:5000", "https://example.com:5000/v2/"},
		{"HTTPS://Example.COM:5000", "https://example.com:5000/v2/"},
		{"http://localhost:5000/", "http://localhost:5000/v2/"},
		{"https://[2001:DB8::1]:5000", "https://[2001:db8::1]:5000/v2/"},
		{"https://[::1]:5000", "https://[::1]:5000/v2/"},
	} {
		got, err := Endpoint(tc.in)
		if err != nil || got.String() != tc.want {
			t.Fatalf("%q: %v %v", tc.in, got, err)
		}
	}
	for _, in := range []string{"", "ftp://host", "https://user:pass@host", "https://host/path", "https://host?q=x", "https://host#x"} {
		if _, err := Endpoint(in); err == nil {
			t.Errorf("accepted %q", in)
		}
	}
}
func TestProbe(t *testing.T) {
	for _, tc := range []struct {
		code       int
		challenge  string
		fail, auth bool
	}{{200, "", false, false}, {401, "Bearer realm=\"https://auth.example/token\"", false, true}, {401, "", true, false}, {404, "", true, false}, {302, "", true, false}} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v2/" || r.Method != "GET" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			w.Header().Set("Docker-Distribution-API-Version", "registry/2.0")
			if tc.challenge != "" {
				w.Header().Set("WWW-Authenticate", tc.challenge)
			}
			w.WriteHeader(tc.code)
		}))
		got, err := Probe(context.Background(), srv.URL)
		srv.Close()
		if (err != nil) != tc.fail || got.AuthenticationRequired != tc.auth || got.StatusCode != tc.code {
			t.Errorf("%d: %+v %v", tc.code, got, err)
		}
	}
}
func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Probe(ctx, "http://127.0.0.1:5000"); err == nil {
		t.Fatal("expected cancellation")
	}
}
