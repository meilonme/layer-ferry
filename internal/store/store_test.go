package store_test

import (
	"context"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	testregistry "github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"layerferry/internal/registry"
	"layerferry/internal/store"
)

type corruptSource struct{ store.Source }

func (s corruptSource) Blob(ctx context.Context, d v1.Descriptor) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("corrupted")), nil
}

func TestPullMultiPlatform(t *testing.T) {
	srv := httptest.NewServer(testregistry.New())
	defer srv.Close()
	ctx := context.Background()
	tag, err := name.NewTag(strings.TrimPrefix(srv.URL, "http://")+"/test/demo:v1", name.Insecure)
	if err != nil {
		t.Fatal(err)
	}
	base, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	platformImage := func(arch string) v1.Image {
		config, err := base.ConfigFile()
		if err != nil {
			t.Fatal(err)
		}
		config = config.DeepCopy()
		config.OS = "linux"
		config.Architecture = arch
		config.Variant = ""
		im, err := mutate.ConfigFile(base, config)
		if err != nil {
			t.Fatal(err)
		}
		return im
	}
	amd, arm, ppc := platformImage("amd64"), platformImage("arm64"), platformImage("ppc64le")
	idx := mutate.AppendManifests(empty.Index,
		mutate.IndexAddendum{Add: amd, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "amd64"}}},
		mutate.IndexAddendum{Add: arm, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm64"}}},
		mutate.IndexAddendum{Add: ppc, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "ppc64le"}}})
	if err = remote.WriteIndex(tag, idx, remote.WithContext(ctx)); err != nil {
		t.Fatal(err)
	}
	c, err := registry.NewClient(srv.URL, registry.Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	src, err := c.ImageSource("test/demo")
	if err != nil {
		t.Fatal(err)
	}
	bad, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	if _, err = bad.Pull(ctx, corruptSource{src}, "v1", "test/demo:v1", "all", nil); err == nil {
		t.Fatal("corruption accepted")
	}
	if list, err := bad.List(); err != nil || len(list) != 0 {
		t.Fatal("failed pull published", err)
	}
	dir := t.TempDir()
	s, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	var downloaded, cached int64
	progress := func(p store.Progress) {
		if p.Cached {
			cached += p.Bytes
		} else {
			downloaded += p.Bytes
		}
	}
	root, err := s.Pull(ctx, src, "v1", "test/demo:v1", "all", progress)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := idx.Digest()
	if err != nil || root.Digest != digest {
		t.Fatal("root index digest changed", err)
	}
	count, err := os.ReadDir(filepath.Join(dir, "blobs", "sha256"))
	if err != nil {
		t.Fatal(err)
	}
	if len(count) != 8 {
		t.Fatalf("expected 8 unique blobs, got %d", len(count))
	}
	if downloaded == 0 {
		t.Fatal("no blobs downloaded")
	}
	downloaded, cached = 0, 0
	_, err = s.Pull(ctx, src, "v1", "test/demo:v1", "all", progress)
	if err != nil || downloaded != 0 || cached == 0 {
		t.Fatalf("cache not reused %d %d %v", downloaded, cached, err)
	}
	single, err := s.Pull(ctx, src, "v1", "test/demo:arm64", "linux/arm64", nil)
	if err != nil {
		t.Fatal(err)
	}
	armDigest, _ := arm.Digest()
	if single.Digest != armDigest {
		t.Fatal("wrong platform")
	}
	if _, err = s.Pull(ctx, src, "v1", "test/demo:v1", "linux/arm64", nil); err == nil {
		t.Fatal("conflicting reference overwritten")
	}
	if _, err = s.Pull(ctx, src, "v1", "test/demo:missing", "linux/s390x", nil); err == nil {
		t.Fatal("missing platform accepted")
	}
	subset, err := s.Pull(ctx, src, "v1", "test/demo:subset", "linux/amd64, linux/arm64", nil)
	if err != nil || subset.Digest == root.Digest {
		t.Fatalf("subset digest: %v %v", subset, err)
	}
	details, err := s.Details(ctx, "test/demo:subset")
	if err != nil || len(details.Platforms) != 2 {
		t.Fatalf("subset details: %+v %v", details, err)
	}
	if err = s.Remove("test/demo:subset"); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Open(dir); err == nil {
		t.Fatal("second store lock accepted")
	}
	if err = s.Retag("test/demo:arm64", "test/demo:alias"); err != nil {
		t.Fatal(err)
	}
	if err = s.Retag("test/demo:arm64", "test/demo:v1"); err == nil {
		t.Fatal("retag overwrote reference")
	}
	detail, err := s.Details(ctx, "test/demo:v1")
	if err != nil || len(detail.Platforms) != 3 || detail.BlobCount != 8 {
		t.Fatalf("detail %+v %v", detail, err)
	}
	if err = s.Remove("test/demo:v1"); err != nil {
		t.Fatal(err)
	}
	preview, err := s.GC(ctx, true)
	if err != nil || preview.Blobs != 6 {
		t.Fatalf("preview %+v %v", preview, err)
	}
	// GC must refuse to remove even an orphan while a live descriptor is missing.
	livePath := filepath.Join(dir, "blobs", "sha256", armDigest.Hex)
	saved, err := os.ReadFile(livePath)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(livePath); err != nil {
		t.Fatal(err)
	}
	if _, err = s.GC(ctx, false); err == nil {
		t.Fatal("GC accepted missing live manifest")
	}
	if err = os.WriteFile(livePath, saved, 0600); err != nil {
		t.Fatal(err)
	}
	check, err := s.GC(ctx, true)
	if err != nil || check != preview {
		t.Fatalf("failed GC deleted files: %+v %v", check, err)
	}
	result, err := s.GC(ctx, false)
	if err != nil || result != preview {
		t.Fatalf("gc %+v %v", result, err)
	}
	if _, err = s.Details(ctx, "test/demo:alias"); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("persisted refs: %v %v", list, err)
	}
}
