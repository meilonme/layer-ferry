package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	v1 "github.com/google/go-containerregistry/pkg/v1"
)

const GiB int64 = 1 << 30

type Limits struct {
	MaxStorageBytes int64
	MaxPullBytes    int64
	MinFreeBytes    int64
}

func DefaultLimits() Limits {
	return Limits{MaxStorageBytes: 100 * GiB, MaxPullBytes: 20 * GiB, MinFreeBytes: 2 * GiB}
}
func (l Limits) Validate() error {
	if l.MaxStorageBytes <= 0 || l.MaxPullBytes <= 0 || l.MinFreeBytes < 0 {
		return errors.New("存储和拉取上限必须大于零，保留空间不能为负数")
	}
	return nil
}

var ErrStorageLimit = errors.New("镜像存储容量达到上限")
var ErrPullLimit = errors.New("单次镜像拉取容量超过上限")
var ErrFreeSpace = errors.New("磁盘可用空间不足")

type Usage struct{ StoredBytes, FreeBytes int64 }

// Count logical regular-file bytes including orphaned blobs and staging.
func (s *Store) usedBytes() (int64, error) {
	var total int64
	err := filepath.WalkDir(s.dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("镜像目录包含非普通文件: %s", path)
		}
		if info.Size() < 0 || total > math.MaxInt64-info.Size() {
			return ErrStorageLimit
		}
		total += info.Size()
		return nil
	})
	return total, err
}
func (s *Store) Usage() (Usage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	used, err := s.usedBytes()
	if err != nil {
		return Usage{}, err
	}
	free, err := diskFreeBytes(s.dir)
	return Usage{used, free}, err
}
func (s *Store) Limits() Limits { return s.limits }
func (s *Store) checkSpace(extra int64) error {
	used, err := s.usedBytes()
	if err != nil {
		return err
	}
	return s.checkSpaceAt(used, extra)
}
func (s *Store) checkSpaceAt(used, extra int64) error {
	if extra < 0 || used < 0 || used > s.limits.MaxStorageBytes || extra > s.limits.MaxStorageBytes-used {
		return fmt.Errorf("%w：当前 %.2f GiB，本次还需 %.2f GiB，上限 %.2f GiB", ErrStorageLimit, float64(used)/float64(GiB), float64(extra)/float64(GiB), float64(s.limits.MaxStorageBytes)/float64(GiB))
	}
	return s.checkFree(extra)
}
func (s *Store) checkFree(extra int64) error {
	free, err := diskFreeBytes(s.dir)
	if err != nil {
		return err
	}
	if free < s.limits.MinFreeBytes || extra > free-s.limits.MinFreeBytes {
		return fmt.Errorf("%w：剩余 %.2f GiB，至少保留 %.2f GiB", ErrFreeSpace, float64(free)/float64(GiB), float64(s.limits.MinFreeBytes)/float64(GiB))
	}
	return nil
}

type quotaWriter struct {
	s    *Store
	w    io.Writer
	used int64
}

func (w *quotaWriter) Write(p []byte) (int, error) {
	if err := w.s.checkSpaceAt(w.used, int64(len(p))); err != nil {
		return 0, err
	}
	n, err := w.w.Write(p)
	w.used += int64(n)
	return n, err
}

// Preflight unique compressed graph before fetching layers. Cached
// descriptors count toward pull size, but not new disk allocation.
type pullPlan struct {
	manifests       map[v1.Hash][]byte
	total, newBytes int64
}

const maxPlanManifestBytes int64 = 64 << 20
const maxPlanDescriptors = 100000

func (s *Store) planPull(ctx context.Context, src Source, root v1.Descriptor, raw []byte) (pullPlan, error) {
	p := pullPlan{manifests: map[v1.Hash][]byte{}}
	seen := map[v1.Hash]v1.Descriptor{}
	var manifestBytes int64
	add := func(d v1.Descriptor) (bool, error) {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if old, ok := seen[d.Digest]; ok {
			if !compatibleDescriptor(old, d) {
				return false, errors.New("conflicting descriptor")
			}
			return false, nil
		}
		if len(seen) >= maxPlanDescriptors {
			return false, errors.New("镜像描述符数量超限")
		}
		if d.Size < 0 || d.Size > s.limits.MaxPullBytes-p.total {
			return false, fmt.Errorf("%w（%.2f GiB）", ErrPullLimit, float64(s.limits.MaxPullBytes)/float64(GiB))
		}
		path, err := s.blobPath(d.Digest)
		if err != nil {
			return false, err
		}
		p.total += d.Size
		seen[d.Digest] = d
		info, err := os.Lstat(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		if err == nil && !info.Mode().IsRegular() {
			return false, errors.New("本地 Blob 不是普通文件")
		}
		if err != nil || info.Size() != d.Size {
			remaining := d.Size
			if _, ok := src.(RangeSource); ok && !isImage(d.MediaType) && !isIndex(d.MediaType) {
				n, e := s.partialSize(d)
				if e != nil {
					return false, e
				}
				remaining -= n
			}
			p.newBytes += remaining
		}
		return true, nil
	}
	var walk func(v1.Descriptor, []byte, int) error
	walk = func(d v1.Descriptor, data []byte, depth int) error {
		if depth > 32 {
			return errors.New("manifest nesting too deep")
		}
		fresh, err := add(d)
		if err != nil || !fresh {
			return err
		}
		if err = verifyManifest(d, data); err != nil {
			return err
		}
		manifestBytes += int64(len(data))
		if manifestBytes > maxPlanManifestBytes {
			return errors.New("Manifest 元数据超过 64 MiB")
		}
		p.manifests[d.Digest] = data
		if isIndex(d.MediaType) {
			var idx v1.IndexManifest
			if err = json.Unmarshal(data, &idx); err != nil {
				return err
			}
			if idx.SchemaVersion != 2 {
				return errors.New("unsupported index schema")
			}
			for _, child := range idx.Manifests {
				if old, ok := seen[child.Digest]; ok {
					if !compatibleDescriptor(old, child) {
						return errors.New("conflicting descriptor")
					}
					continue
				}
				if child.Size < 0 || child.Size > maxManifest || child.Size > s.limits.MaxPullBytes-p.total {
					return ErrPullLimit
				}
				actual, b, err := src.Manifest(ctx, child.Digest.String())
				if err != nil {
					return err
				}
				if actual.Digest != child.Digest || actual.Size != child.Size || actual.MediaType != child.MediaType {
					return errors.New("child manifest descriptor mismatch")
				}
				if err = walk(child, b, depth+1); err != nil {
					return err
				}
			}
		} else if isImage(d.MediaType) {
			var im v1.Manifest
			if err = json.Unmarshal(data, &im); err != nil {
				return err
			}
			if im.SchemaVersion != 2 || im.Config.Size > maxManifest {
				return errors.New("invalid image schema or config size")
			}
			for _, blob := range append([]v1.Descriptor{im.Config}, im.Layers...) {
				if _, err = add(blob); err != nil {
					return err
				}
			}
		} else {
			return errors.New("unsupported manifest type")
		}
		return nil
	}
	if err := walk(root, raw, 0); err != nil {
		return p, err
	}
	if p.newBytes > 0 {
		if err := s.checkSpace(p.newBytes); err != nil {
			return p, err
		}
	}
	return p, nil
}
