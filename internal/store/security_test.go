package store

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func descriptor(mt types.MediaType, raw []byte) v1.Descriptor {
	return v1.Descriptor{MediaType: mt, Size: int64(len(raw)), Digest: v1.Hash{Algorithm: "sha256", Hex: fmt.Sprintf("%x", sha256.Sum256(raw))}}
}

type testSource struct {
	root     v1.Descriptor
	manifest []byte
	blobs    map[v1.Hash][]byte
}

func (s testSource) Manifest(context.Context, string) (v1.Descriptor, []byte, error) {
	return s.root, s.manifest, nil
}
func (s testSource) Blob(_ context.Context, d v1.Descriptor) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.blobs[d.Digest])), nil
}
func makeSource(t *testing.T, duplicate bool) testSource {
	t.Helper()
	cfg := []byte(`{"architecture":"amd64","os":"linux","rootfs":{"type":"layers","diff_ids":["sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"]}}`)
	layer := []byte("test-layer")
	c, l := descriptor(types.OCIConfigJSON, cfg), descriptor(types.OCILayer, layer)
	layers := []v1.Descriptor{l}
	if duplicate {
		bad := l
		bad.Size++
		layers = append(layers, bad)
	}
	raw, err := json.Marshal(v1.Manifest{SchemaVersion: 2, MediaType: types.OCIManifestSchema1, Config: c, Layers: layers})
	if err != nil {
		t.Fatal(err)
	}
	return testSource{descriptor(types.OCIManifestSchema1, raw), raw, map[v1.Hash][]byte{c.Digest: cfg, l.Digest: layer}}
}
func TestConflictingDescriptor(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.Pull(context.Background(), makeSource(t, true), "tag", "demo:test", "all", nil); err == nil {
		t.Fatal("conflicting descriptor accepted")
	}
	refs, err := s.List()
	if err != nil || len(refs) != 0 {
		t.Fatal("bad manifest published")
	}
}
func TestGCRefusesCorruptLiveBlob(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	src := makeSource(t, false)
	if _, err = s.Pull(context.Background(), src, "tag", "demo:test", "all", nil); err != nil {
		t.Fatal(err)
	}
	orphan := descriptor(types.OCILayer, []byte("orphan"))
	p, _ := s.blobPath(orphan.Digest)
	if err = os.WriteFile(p, []byte("orphan"), 0600); err != nil {
		t.Fatal(err)
	}
	for d, data := range src.blobs {
		if string(data) == "test-layer" {
			fp, _ := s.blobPath(d)
			if err = os.WriteFile(fp, bytes.Repeat([]byte("x"), len(data)), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err = s.GC(context.Background(), false); err == nil {
		t.Fatal("GC accepted same-size corruption")
	}
	if _, err = os.Stat(p); err != nil {
		t.Fatal("orphan removed before integrity check")
	}
}
func TestMissingIndexNonemptyStore(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pull(context.Background(), makeSource(t, false), "tag", "demo:test", "all", nil); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(dir, "index.json")
	if err = os.Remove(index); err != nil {
		t.Fatal(err)
	}
	if s, err = Open(dir); err == nil {
		s.Close()
		t.Fatal("nonempty store reinitialized")
	}
	if _, err = os.Stat(index); !os.IsNotExist(err) {
		t.Fatal("index unexpectedly recreated")
	}
}
func TestNestedArchiveLimit(t *testing.T) {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	if _, err := gz.Write(bytes.Repeat([]byte("a"), 100)); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "nested.tar")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(f)
	for _, n := range []string{"a.tar.gz", "b.tar.gz"} {
		if err = tw.WriteHeader(&tar.Header{Name: n, Mode: 0600, Size: int64(b.Len())}); err != nil {
			t.Fatal(err)
		}
		if _, err = tw.Write(b.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	tw.Close()
	f.Close()
	names := map[string]bool{"a.tar.gz": true, "b.tar.gz": true}
	if err = preflightDockerLayers(context.Background(), file, names, 199); err == nil {
		t.Fatal("cumulative limit not enforced")
	}
	if err = preflightDockerLayers(context.Background(), file, names, 200); err != nil {
		t.Fatal(err)
	}
}
