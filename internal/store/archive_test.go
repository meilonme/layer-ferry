package store_test

import (
	"archive/tar"
	"context"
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

func TestArchiveAndPush(t *testing.T) {
	ctx := context.Background()
	srcSrv := httptest.NewServer(testregistry.New())
	defer srcSrv.Close()
	dstSrv := httptest.NewServer(testregistry.New())
	defer dstSrv.Close()
	base, err := random.Image(4096, 2)
	if err != nil {
		t.Fatal(err)
	}
	cf, err := base.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	cf = cf.DeepCopy()
	cf.OS = "linux"
	cf.Architecture = "amd64"
	cf.Variant = ""
	amd, err := mutate.ConfigFile(base, cf)
	if err != nil {
		t.Fatal(err)
	}
	cf = cf.DeepCopy()
	cf.Architecture = "arm64"
	arm, err := mutate.ConfigFile(base, cf)
	if err != nil {
		t.Fatal(err)
	}
	index := mutate.AppendManifests(empty.Index,
		mutate.IndexAddendum{Add: amd, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "amd64"}}},
		mutate.IndexAddendum{Add: arm, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm64"}}})
	tag, err := name.NewTag(strings.TrimPrefix(srcSrv.URL, "http://")+"/demo/test:v1", name.Insecure)
	if err != nil {
		t.Fatal(err)
	}
	if err = remote.WriteIndex(tag, index); err != nil {
		t.Fatal(err)
	}
	c, err := registry.NewClient(srcSrv.URL, registry.Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	src, err := c.ImageSource("demo/test")
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	root, err := s.Pull(ctx, src, "v1", "demo/test:v1", "all", nil)
	if err != nil {
		t.Fatal(err)
	}
	single, err := s.Pull(ctx, src, "v1", "demo/test:amd64", "linux/amd64", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Retag("demo/test:amd64", "demo/test:alias"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, compressed := range []bool{false, true} {
		ext := ".tar"
		if compressed {
			ext += ".gz"
		}
		archive := filepath.Join(dir, "oci"+ext)
		refs := []string{"demo/test:v1", "demo/test:amd64"}
		if err = s.Export(ctx, refs, archive, store.OCIArchive, compressed, nil); err != nil {
			t.Fatal(err)
		}
		if err = s.Export(ctx, refs, archive, store.OCIArchive, compressed, nil); err == nil {
			t.Fatal("overwrote archive")
		}
		other, err := store.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer other.Close()
			got, err := other.Import(ctx, archive, nil)
			if err != nil || len(got) != 2 {
				t.Fatalf("OCI import %v %v", got, err)
			}
			d, err := other.Details(ctx, "demo/test:v1")
			if err != nil || d.Digest != root.Digest.String() || len(d.Platforms) != 2 {
				t.Fatalf("OCI details %+v %v", d, err)
			}
			got, err = other.Import(ctx, archive, nil)
			if err != nil || len(got) != 0 {
				t.Fatalf("duplicate import %v %v", got, err)
			}
		}()
		archive = filepath.Join(dir, "docker"+ext)
		if err = s.Export(ctx, []string{"demo/test:v1"}, archive, store.DockerArchive, compressed, nil); err == nil {
			t.Fatal("multiarch docker archive accepted")
		}
		if err = s.Export(ctx, []string{"demo/test:amd64", "demo/test:alias"}, archive, store.DockerArchive, compressed, nil); err != nil {
			t.Fatal(err)
		}
		other, err = store.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer other.Close()
			got, err := other.Import(ctx, archive, nil)
			if err != nil || len(got) != 2 {
				t.Fatalf("Docker import %v %v", got, err)
			}
			list, err := other.List()
			if err != nil || len(list) != 2 {
				t.Fatalf("Docker refs %v %v", list, err)
			}
			for _, r := range list {
				d, err := other.Details(ctx, store.Ref(r))
				if err != nil || len(d.Platforms) != 1 || d.Platforms[0] != "linux/amd64" {
					t.Fatalf("Docker details %+v %v", d, err)
				}
			}
		}()
	}
	dest, err := registry.NewClient(dstSrv.URL, registry.Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	target, err := dest.PushTarget("mirror/test", "v1", false)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Push(ctx, "demo/test:v1", target, func(int64, int64) {}); err != nil {
		t.Fatal(err)
	}
	info, err := dest.Manifest(ctx, "mirror/test", "v1")
	if err != nil || info.Digest != root.Digest.String() {
		t.Fatalf("push index %+v %v", info, err)
	}
	if err = s.Push(ctx, "demo/test:v1", target, nil); err != nil {
		t.Fatal(err)
	}
	if err = s.Push(ctx, "demo/test:amd64", target, nil); err == nil {
		t.Fatal("conflicting target overwritten")
	}
	singleTarget, err := dest.PushTarget("mirror/test", "amd64", false)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Push(ctx, "demo/test:amd64", singleTarget, nil); err != nil {
		t.Fatal(err)
	}
	info, err = dest.Manifest(ctx, "mirror/test", "amd64")
	if err != nil || info.Digest != single.Digest.String() {
		t.Fatalf("push image %+v %v", info, err)
	}
}
func TestUnsafeArchive(t *testing.T) {
	s, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, h := range []*tar.Header{
		{Name: "../escape", Mode: 0600, Size: 1, Typeflag: tar.TypeReg},
		{Name: "C:/escape", Mode: 0600, Size: 1, Typeflag: tar.TypeReg},
		{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "../escape"},
	} {
		file := filepath.Join(t.TempDir(), "unsafe.tar")
		f, err := os.Create(file)
		if err != nil {
			t.Fatal(err)
		}
		tw := tar.NewWriter(f)
		if err = tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			tw.Write([]byte("x"))
		}
		tw.Close()
		f.Close()
		if _, err = s.Import(context.Background(), file, nil); err == nil {
			t.Fatalf("unsafe archive %d accepted", i)
		}
	}
	list, err := s.List()
	if err != nil || len(list) != 0 {
		t.Fatal("unsafe archive published")
	}
}
