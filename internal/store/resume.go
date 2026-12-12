package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
)

type RangeSource interface {
	BlobFrom(context.Context, v1.Descriptor, int64) (io.ReadCloser, int64, error)
}

func (s *Store) resumePath(d v1.Descriptor) (string, error) {
	path, err := s.blobPath(d.Digest)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), ".resume-"+d.Digest.Hex), nil
}
func (s *Store) partialSize(d v1.Descriptor) (int64, error) {
	path, err := s.resumePath(d)
	if err != nil {
		return 0, err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, errors.New("invalid resume file")
	}
	if info.Size() > d.Size {
		return 0, nil
	}
	return info.Size(), nil
}
func retryable(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNABORTED) || errors.Is(err, syscall.EPIPE) {
		return true
	}
	var httpErr *transport.Error
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode == 408 || httpErr.StatusCode == 429 || httpErr.StatusCode >= 500 && httpErr.StatusCode <= 599
	}
	var ne net.Error
	return errors.As(err, &ne) && (ne.Timeout() || ne.Temporary())
}
func (s *Store) pullBlob(ctx context.Context, src Source, d v1.Descriptor, onRead func(int64)) (bool, error) {
	rs, ok := src.(RangeSource)
	if !ok {
		return s.put(ctx, d, func() (io.ReadCloser, error) { return src.Blob(ctx, d) }, onRead)
	}
	path, err := s.blobPath(d.Digest)
	if err != nil {
		return false, err
	}
	// Verify a present complete CAS entry using the ordinary verifier.
	if _, err = os.Lstat(path); err == nil {
		cached, err := s.put(ctx, d, func() (io.ReadCloser, error) { return nil, errResumeNeeded }, nil)
		if err == nil {
			return cached, nil
		}
		if !errors.Is(err, errResumeNeeded) {
			return false, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if err = ctx.Err(); err != nil {
			return false, err
		}
		last = s.resumeOnce(ctx, rs, d, path, onRead)
		if last == nil {
			return false, nil
		}
		if !retryable(last) {
			return false, last
		}
		if attempt < 2 {
			timer := time.NewTimer(time.Duration(1<<attempt) * 250 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return false, ctx.Err()
			case <-timer.C:
			}
		}
	}
	return false, last
}

var errResumeNeeded = errors.New("blob needs download")

func (s *Store) resumeOnce(ctx context.Context, src RangeSource, d v1.Descriptor, target string, onRead func(int64)) error {
	partial, err := s.resumePath(d)
	if err != nil {
		return err
	}
	info, err := os.Lstat(partial)
	if err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("invalid resume file")
		}
		if info.Size() > d.Size {
			if err = os.Remove(partial); err != nil {
				return err
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return err
	}
	offset := info.Size()
	used, err := s.usedBytes()
	if err != nil {
		return err
	}
	if offset < d.Size {
		if err = s.checkSpaceAt(used, d.Size-offset); err != nil {
			return err
		}
		r, start, err := src.BlobFrom(ctx, d, offset)
		if err != nil {
			return err
		}
		defer r.Close()
		if start != offset {
			if start != 0 {
				return errors.New("unexpected resume offset")
			}
			if err = f.Truncate(0); err != nil {
				return err
			}
			used -= offset
			offset = 0
			if err = s.checkSpaceAt(used, d.Size); err != nil {
				return err
			}
		}
		if _, err = f.Seek(offset, io.SeekStart); err != nil {
			return err
		}
		n, copyErr := io.CopyBuffer(&quotaWriter{s: s, w: f, used: used}, io.LimitReader(countReader{r: contextReader{ctx, r}, onRead: onRead}, d.Size-offset), make([]byte, 1<<20))
		if copyErr != nil {
			_ = f.Sync()
			return copyErr
		}
		if n != d.Size-offset {
			_ = f.Sync()
			return io.ErrUnexpectedEOF
		}
		var extra [1]byte
		if n, e := io.ReadFull(contextReader{ctx, r}, extra[:]); n != 0 || e != io.EOF {
			if n != 0 {
				f.Close()
				_ = os.Remove(partial)
				return errors.New("blob exceeds descriptor size")
			}
			// All declared bytes are present. A timeout awaiting EOF must not
			// publish them on a later retry without a completed response.
			_ = f.Truncate(d.Size - 1)
			_ = f.Sync()
			return e
		}
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	hash := sha256.New()
	n, err := io.Copy(hash, contextReader{ctx, f})
	if err != nil {
		return err
	}
	if n != d.Size || hex.EncodeToString(hash.Sum(nil)) != d.Digest.Hex {
		f.Close()
		_ = os.Remove(partial)
		return fmt.Errorf("blob digest mismatch %s", d.Digest)
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return os.Rename(partial, target)
}
