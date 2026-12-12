package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"layerferry/internal/registry"
)

func TestHTTPResumeAfterDisconnect(t *testing.T) {
	data := []byte("0123456789abcdef")
	d := descriptor(types.OCILayer, data)
	for _, ignore := range []bool{false, true} {
		t.Run(fmt.Sprint("ignore-range=", ignore), func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v2/" {
					w.Write([]byte("{}"))
					return
				}
				if !strings.HasSuffix(r.URL.Path, d.Digest.String()) {
					http.NotFound(w, r)
					return
				}
				calls++
				if calls == 1 {
					w.Header().Set("Content-Length", fmt.Sprint(len(data)))
					w.Write(data[:5])
					return
				}
				if r.Header.Get("Range") != "bytes=5-" {
					t.Errorf("unexpected range %q", r.Header.Get("Range"))
				}
				if ignore {
					w.Write(data)
					return
				}
				w.Header().Set("Content-Range", fmt.Sprintf("bytes 5-%d/%d", len(data)-1, len(data)))
				w.WriteHeader(206)
				w.Write(data[5:])
			}))
			defer srv.Close()
			c, err := registry.NewClient(srv.URL, registry.Credentials{})
			if err != nil {
				t.Fatal(err)
			}
			src, err := c.ImageSource("demo")
			if err != nil {
				t.Fatal(err)
			}
			s, err := OpenWithLimits(t.TempDir(), Limits{MaxStorageBytes: 1 << 20, MaxPullBytes: 1 << 20})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			cached, err := s.pullBlob(context.Background(), src, d, nil)
			if err != nil || cached || calls != 2 {
				t.Fatalf("cached=%v calls=%d err=%v", cached, calls, err)
			}
			fp, _ := s.blobPath(d.Digest)
			got, err := os.ReadFile(fp)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatal("wrong blob", err)
			}
			partial, _ := s.resumePath(d)
			if _, err = os.Stat(partial); !os.IsNotExist(err) {
				t.Fatal("partial not removed")
			}
		})
	}
}

type memoryRange struct {
	data   []byte
	offset int64
	fail   error
	calls  int
}

func (r *memoryRange) Blob(context.Context, v1.Descriptor) (io.ReadCloser, error) {
	return nil, errors.New("unexpected full blob API")
}
func (r *memoryRange) Manifest(context.Context, string) (v1.Descriptor, []byte, error) {
	return v1.Descriptor{}, nil, errors.New("unexpected manifest")
}
func (r *memoryRange) BlobFrom(_ context.Context, d v1.Descriptor, offset int64) (io.ReadCloser, int64, error) {
	r.offset = offset
	r.calls++
	if r.fail != nil {
		return nil, 0, r.fail
	}
	return io.NopCloser(bytes.NewReader(r.data[offset:])), offset, nil
}
func TestResumeRejectsCorruptPrefix(t *testing.T) {
	data := []byte("0123456789abcdef")
	d := descriptor(types.OCILayer, data)
	s, err := OpenWithLimits(t.TempDir(), Limits{MaxStorageBytes: 1 << 20, MaxPullBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	partial, _ := s.resumePath(d)
	if err = os.WriteFile(partial, []byte("wrong"), 0600); err != nil {
		t.Fatal(err)
	}
	src := &memoryRange{data: data}
	if _, err = s.pullBlob(context.Background(), src, d, nil); err == nil {
		t.Fatal("bad prefix accepted")
	}
	if src.calls != 1 {
		t.Fatal("integrity error retried")
	}
	fp, _ := s.blobPath(d.Digest)
	if _, err = os.Stat(fp); !os.IsNotExist(err) {
		t.Fatal("corrupt blob published")
	}
	if _, err = os.Stat(partial); !os.IsNotExist(err) {
		t.Fatal("corrupt partial retained")
	}
	if _, err = s.pullBlob(context.Background(), src, d, nil); err != nil || src.offset != 0 {
		t.Fatalf("clean retry %v offset %d", err, src.offset)
	}
}

type fullDiskWriter struct{}

func (fullDiskWriter) Write(p []byte) (int, error) { return min(2, len(p)), syscall.ENOSPC }
func TestQuotaWriterDiskFull(t *testing.T) {
	s, err := OpenWithLimits(t.TempDir(), Limits{MaxStorageBytes: 1 << 20, MaxPullBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	u, err := s.usedBytes()
	if err != nil {
		t.Fatal(err)
	}
	w := quotaWriter{s: s, w: fullDiskWriter{}, used: u}
	n, err := w.Write([]byte("abcdef"))
	if n != 2 || !errors.Is(err, syscall.ENOSPC) || w.used != u+2 {
		t.Fatalf("partial write accounting n=%d used=%d err=%v", n, w.used, err)
	}
}
func TestNoRetryForDiskFull(t *testing.T) {
	if retryable(syscall.ENOSPC) {
		t.Fatal("disk-full error should not be retried")
	}
	s, err := OpenWithLimits(t.TempDir(), Limits{MaxStorageBytes: 1 << 20, MaxPullBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	data := []byte("abcdef")
	d := descriptor(types.OCILayer, data)
	src := &memoryRange{data: data, fail: syscall.ENOSPC}
	if _, err = s.pullBlob(context.Background(), src, d, nil); !errors.Is(err, syscall.ENOSPC) || src.calls != 1 {
		t.Fatalf("calls %d err %v", src.calls, err)
	}
	fp, _ := s.blobPath(d.Digest)
	if _, err = os.Stat(fp); !os.IsNotExist(err) {
		t.Fatal("failed blob published")
	}
}

type crashReader struct {
	sent  bool
	ready string
}

func (r *crashReader) Read(p []byte) (int, error) {
	if !r.sent {
		r.sent = true
		return copy(p, "01234"), nil
	}
	if err := os.WriteFile(r.ready, []byte("ready"), 0600); err != nil {
		return 0, err
	}
	for {
		time.Sleep(time.Second)
	}
}
func (r *crashReader) Close() error { return nil }

type crashRange struct{ ready string }

func (r crashRange) Blob(context.Context, v1.Descriptor) (io.ReadCloser, error) {
	return nil, errors.New("unexpected Blob")
}
func (r crashRange) Manifest(context.Context, string) (v1.Descriptor, []byte, error) {
	return v1.Descriptor{}, nil, errors.New("unexpected manifest")
}
func (r crashRange) BlobFrom(context.Context, v1.Descriptor, int64) (io.ReadCloser, int64, error) {
	return &crashReader{ready: r.ready}, 0, nil
}
func TestResumeCrashHelper(t *testing.T) {
	dir := os.Getenv("DOCKER_UI_CRASH_TEST_DIR")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	s, err := OpenWithLimits(filepath.Join(dir, "store"), Limits{MaxStorageBytes: 1 << 20, MaxPullBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d := descriptor(types.OCILayer, []byte("0123456789abcdef"))
	if _, err = s.pullBlob(context.Background(), crashRange{ready: filepath.Join(dir, "ready")}, d, nil); err != nil {
		t.Fatal(err)
	}
}
func TestResumeAfterProcessKill(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestResumeCrashHelper$", "-test.count=1")
	cmd.Env = append(os.Environ(), "DOCKER_UI_CRASH_TEST_DIR="+dir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child never wrote partial blob")
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	s, err := OpenWithLimits(filepath.Join(dir, "store"), Limits{MaxStorageBytes: 1 << 20, MaxPullBytes: 1 << 20})
	if err != nil {
		t.Fatal("process lock not released", err)
	}
	defer s.Close()
	data := []byte("0123456789abcdef")
	d := descriptor(types.OCILayer, data)
	n, err := s.partialSize(d)
	if err != nil || n != 5 {
		t.Fatalf("partial size %d %v", n, err)
	}
	src := &memoryRange{data: data}
	if _, err = s.pullBlob(context.Background(), src, d, nil); err != nil || src.offset != 5 {
		t.Fatalf("resume offset %d err %v", src.offset, err)
	}
	fp, _ := s.blobPath(d.Digest)
	got, err := os.ReadFile(fp)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("wrong resumed bytes", err)
	}
}
