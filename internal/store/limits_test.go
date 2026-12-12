package store

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
)

type countingSource struct {
	testSource
	calls int
}

func (s *countingSource) Blob(ctx context.Context, d v1.Descriptor) (io.ReadCloser, error) {
	s.calls++
	return s.testSource.Blob(ctx, d)
}
func totalBytes(s testSource) int64 {
	n := s.root.Size
	for _, b := range s.blobs {
		n += int64(len(b))
	}
	return n
}
func TestPullBudgetBeforeBlobDownload(t *testing.T) {
	src := &countingSource{testSource: makeSource(t, false)}
	total := totalBytes(src.testSource)
	s, err := OpenWithLimits(t.TempDir(), Limits{MaxStorageBytes: 1 << 20, MaxPullBytes: total - 1})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.Pull(context.Background(), src, "tag", "demo:test", "all", nil); !errors.Is(err, ErrPullLimit) {
		t.Fatalf("expected pull limit, got %v", err)
	}
	if src.calls != 0 {
		t.Fatal("opened blob before budget check")
	}
	refs, err := s.List()
	if err != nil || len(refs) != 0 {
		t.Fatal("published rejected image")
	}
}
func TestQuotaAndCacheAccounting(t *testing.T) {
	dir := t.TempDir()
	src := &countingSource{testSource: makeSource(t, false)}
	total := totalBytes(src.testSource)
	s, err := OpenWithLimits(dir, Limits{MaxStorageBytes: 1 << 20, MaxPullBytes: total})
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.Usage()
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = OpenWithLimits(dir, Limits{MaxStorageBytes: u.StoredBytes + total - 1, MaxPullBytes: total})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pull(context.Background(), src, "tag", "demo:test", "all", nil); !errors.Is(err, ErrStorageLimit) {
		t.Fatalf("expected quota, got %v", err)
	}
	if src.calls != 0 {
		t.Fatal("downloaded over-quota blob")
	}
	s.Close()
	s, err = OpenWithLimits(dir, Limits{MaxStorageBytes: 1 << 20, MaxPullBytes: total})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pull(context.Background(), src, "tag", "demo:test", "all", nil); err != nil {
		t.Fatal(err)
	}
	u, err = s.Usage()
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	// Existing data can be opened when a new limit is below current usage.
	s, err = OpenWithLimits(dir, Limits{MaxStorageBytes: u.StoredBytes - 1, MaxPullBytes: total})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	src.calls = 0
	if _, err = s.Pull(context.Background(), src, "tag", "demo:test", "all", nil); err != nil {
		t.Fatal("cached existing ref should work", err)
	}
	if src.calls != 0 {
		t.Fatal("re-downloaded cached bytes")
	}
	if err = s.Retag("demo:test", "demo:extra"); !errors.Is(err, ErrStorageLimit) {
		t.Fatalf("new ref exceeded quota: %v", err)
	}
	if err = s.Remove("demo:test"); err != nil {
		t.Fatal("remove must remain possible", err)
	}
	result, err := s.GC(context.Background(), false)
	if err != nil || result.Blobs != 3 {
		t.Fatalf("GC %+v %v", result, err)
	}
}
func TestFreeSpaceAndArchiveSpoolBudget(t *testing.T) {
	dir := t.TempDir()
	src := &countingSource{testSource: makeSource(t, false)}
	s, err := OpenWithLimits(dir, Limits{MaxStorageBytes: 1 << 20, MaxPullBytes: 1 << 20, MinFreeBytes: math.MaxInt64})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pull(context.Background(), src, "tag", "demo:test", "all", nil); !errors.Is(err, ErrFreeSpace) {
		t.Fatalf("expected free space error, got %v", err)
	}
	if src.calls != 0 {
		t.Fatal("opened blob despite low space")
	}
	u, err := s.Usage()
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = OpenWithLimits(dir, Limits{MaxStorageBytes: u.StoredBytes + 512, MaxPullBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var data bytes.Buffer
	gz := gzip.NewWriter(&data)
	gz.Write(bytes.Repeat([]byte("a"), 4096))
	gz.Close()
	file := filepath.Join(t.TempDir(), "big.tar.gz")
	if err = os.WriteFile(file, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Import(context.Background(), file, nil); !errors.Is(err, ErrStorageLimit) {
		t.Fatalf("expected staging quota, got %v", err)
	}
	after, err := s.Usage()
	if err != nil || after.StoredBytes != u.StoredBytes {
		t.Fatalf("temporary file leak: %+v %v", after, err)
	}
}
func TestStagingQuotaAndGC(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenWithLimits(dir, Limits{MaxStorageBytes: 1 << 20, MaxPullBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, p := range []string{filepath.Join(dir, ".import-123.tar"), filepath.Join(dir, ".tmp-456"), filepath.Join(dir, "blobs", "sha256", ".partial-789"), filepath.Join(dir, "keep.txt")} {
		if err = os.WriteFile(p, []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before, err := s.Usage()
	if err != nil {
		t.Fatal(err)
	}
	preview, err := s.GC(context.Background(), true)
	if err != nil || preview.StagingFiles != 3 || preview.Bytes != 9 {
		t.Fatalf("preview %+v %v", preview, err)
	}
	result, err := s.GC(context.Background(), false)
	if err != nil || result != preview {
		t.Fatalf("GC %+v %v", result, err)
	}
	after, err := s.Usage()
	if err != nil || before.StoredBytes-after.StoredBytes != 9 {
		t.Fatalf("usage %+v %+v %v", before, after, err)
	}
	if _, err = os.Stat(filepath.Join(dir, "keep.txt")); err != nil {
		t.Fatal("unrelated file removed")
	}
}
