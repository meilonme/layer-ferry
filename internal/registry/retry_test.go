package registry

import (
	"context"
	"errors"
	testregistry "github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"net/http/httptest"
	"testing"
)

func TestPushRetryRechecksTarget(t *testing.T) {
	srv := httptest.NewServer(testregistry.New())
	defer srv.Close()
	c, err := NewClient(srv.URL, Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	img, err := random.Image(100, 1)
	if err != nil {
		t.Fatal(err)
	}
	other, err := random.Image(100, 1)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := img.Digest()
	if err != nil {
		t.Fatal(err)
	}
	target, err := c.PushTarget("demo", "test", false)
	if err != nil {
		t.Fatal(err)
	}
	attempts := 0
	err = target.write(context.Background(), digest, nil, func(opts ...remote.Option) error {
		attempts++
		if attempts == 1 {
			return &transport.Error{StatusCode: 503}
		}
		return remote.Write(target.ref, img, opts...)
	})
	if err != nil || attempts != 2 {
		t.Fatalf("attempts %d err %v", attempts, err)
	}
	target, err = c.PushTarget("demo", "conflict", false)
	if err != nil {
		t.Fatal(err)
	}
	attempts = 0
	err = target.write(context.Background(), digest, nil, func(opts ...remote.Option) error {
		attempts++
		if e := remote.Write(target.ref, other, opts...); e != nil {
			return e
		}
		return &transport.Error{StatusCode: 503}
	})
	if err == nil || attempts != 1 {
		t.Fatalf("conflict was overwritten: attempts %d err %v", attempts, err)
	}
	actual, err := remote.Head(target.ref, c.options(context.Background())...)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := other.Digest()
	if actual.Digest != want {
		t.Fatal("target changed")
	}
}
func TestRetryClassification(t *testing.T) {
	for _, code := range []int{400, 401, 403, 404, 409} {
		calls := 0
		err := retryOperation(context.Background(), 3, func() error { calls++; return &transport.Error{StatusCode: code} })
		if err == nil || calls != 1 {
			t.Fatalf("status %d attempted %d", code, calls)
		}
	}
	calls := 0
	err := retryOperation(context.Background(), 3, func() error {
		calls++
		if calls == 1 {
			return &transport.Error{StatusCode: 503}
		}
		return nil
	})
	if err != nil || calls != 2 {
		t.Fatalf("%d %v", calls, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	calls = 0
	err = retryOperation(ctx, 3, func() error { calls++; cancel(); return &transport.Error{StatusCode: 503} })
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("%d %v", calls, err)
	}
}
