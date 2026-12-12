package registry

import (
	"context"
	"fmt"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBlobRangeValidation(t *testing.T) {
	for _, tc := range []struct {
		header, encoding string
		ok               bool
	}{{"bytes 3-5/6", "", true}, {"bytes 2-5/6", "", false}, {"bytes 3-5/7", "", false}, {"bytes 3-5/6", "gzip", false}} {
		t.Run(tc.header+tc.encoding, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v2/" {
					w.Write([]byte("{}"))
					return
				}
				if r.Header.Get("Range") != "bytes=3-" {
					t.Error("range missing")
				}
				w.Header().Set("Content-Range", tc.header)
				if tc.encoding != "" {
					w.Header().Set("Content-Encoding", tc.encoding)
				}
				w.WriteHeader(206)
				w.Write([]byte("def"))
			}))
			defer srv.Close()
			c, err := NewClient(srv.URL, Credentials{})
			if err != nil {
				t.Fatal(err)
			}
			src, err := c.ImageSource("demo")
			if err != nil {
				t.Fatal(err)
			}
			h, err := v1.NewHash("sha256:" + fmt.Sprintf("%064x", 1))
			if err != nil {
				t.Fatal(err)
			}
			b, offset, err := src.BlobFrom(context.Background(), v1.Descriptor{Digest: h, Size: 6}, 3)
			if (err == nil) != tc.ok {
				t.Fatalf("offset %d err %v", offset, err)
			}
			if b != nil {
				defer b.Close()
				got, err := io.ReadAll(b)
				if err != nil || string(got) != "def" || offset != 3 {
					t.Fatal(string(got), err)
				}
			}
		})
	}
}
