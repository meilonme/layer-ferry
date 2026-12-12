// Package store owns the local OCI image layout. No Docker daemon is used.
package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

const refKey = "org.opencontainers.image.ref.name"
const maxManifest = 16 << 20

type Source interface {
	Manifest(context.Context, string) (v1.Descriptor, []byte, error)
	Blob(context.Context, v1.Descriptor) (io.ReadCloser, error)
}
type Progress struct {
	Digest   string
	Bytes    int64
	Cached   bool
	Manifest bool // Bytes describe manifest storage, not streamed network bytes.
}
type Store struct {
	dir    string
	mu     sync.Mutex
	lock   *os.File
	limits Limits
}

func Open(dir string) (*Store, error) { return OpenWithLimits(dir, DefaultLimits()) }
func OpenWithLimits(dir string, limits Limits) (*Store, error) {
	if err := limits.Validate(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "blobs", "sha256"), 0700); err != nil {
		return nil, err
	}
	lock, err := lockFile(filepath.Join(dir, ".store.lock"))
	if err != nil {
		return nil, err
	}
	s := &Store{dir: dir, lock: lock, limits: limits}
	ok := false
	defer func() {
		if !ok {
			lock.Close()
		}
	}()
	layout := filepath.Join(dir, "oci-layout")
	if data, err := os.ReadFile(layout); errors.Is(err, os.ErrNotExist) {
		if err := atomicWrite(layout, []byte(`{"imageLayoutVersion":"1.0.0"}`)); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else {
		var version struct{ ImageLayoutVersion string }
		if err := json.Unmarshal(data, &version); err != nil || version.ImageLayoutVersion != "1.0.0" {
			return nil, errors.New("invalid OCI layout")
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "index.json")); errors.Is(err, os.ErrNotExist) {
		blobs, err := os.ReadDir(filepath.Join(dir, "blobs", "sha256"))
		if err != nil {
			return nil, err
		}
		if len(blobs) > 0 {
			return nil, errors.New("index.json 缺失但镜像存储非空；拒绝初始化，以免垃圾回收误删数据")
		}
		if err := s.writeIndex(&v1.IndexManifest{SchemaVersion: 2, MediaType: types.OCIImageIndex, Manifests: []v1.Descriptor{}}); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if _, err := s.readIndex(); err != nil {
		return nil, err
	}
	ok = true
	return s, nil
}

// Close releases the process-wide store lock after active operations finish.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lock == nil {
		return nil
	}
	err := s.lock.Close()
	s.lock = nil
	return err
}
func atomicWrite(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
func (s *Store) readIndex() (*v1.IndexManifest, error) {
	if s.lock == nil {
		return nil, errors.New("image store closed")
	}
	data, err := os.ReadFile(filepath.Join(s.dir, "index.json"))
	if err != nil {
		return nil, err
	}
	var idx v1.IndexManifest
	if err = json.Unmarshal(data, &idx); err != nil {
		return nil, err
	}
	if idx.SchemaVersion != 2 {
		return nil, errors.New("unsupported local index schema")
	}
	for _, d := range idx.Manifests {
		if _, err = s.blobPath(d.Digest); err != nil {
			return nil, err
		}
	}
	return &idx, nil
}
func (s *Store) writeIndex(idx *v1.IndexManifest) error {
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, "index.json")
	if old, err := os.Stat(path); err == nil && int64(len(data)) > old.Size() {
		// A growing index requires temporary space for the full new index.
		if err = s.checkSpace(int64(len(data))); err != nil {
			return err
		}
	}
	// Initialization and shrinking/deleting references remain possible
	// even when a pre-existing store is already over quota.
	return atomicWrite(path, data)
}
func (s *Store) List() ([]v1.Descriptor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, err := s.readIndex()
	if err != nil {
		return nil, err
	}
	return idx.Manifests, nil
}
func Ref(d v1.Descriptor) string { return d.Annotations[refKey] }
func (s *Store) blobPath(h v1.Hash) (string, error) {
	if h.Algorithm != "sha256" || len(h.Hex) != 64 || h.Hex != strings.ToLower(h.Hex) {
		return "", errors.New("unsupported blob digest")
	}
	if _, err := hex.DecodeString(h.Hex); err != nil {
		return "", err
	}
	return filepath.Join(s.dir, "blobs", "sha256", h.Hex), nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

// put verifies both size and SHA256, including existing CAS entries. A failed
// transfer never becomes a visible blob. The reader is opened only if needed.
type countReader struct {
	r      io.Reader
	onRead func(int64)
}

func (r countReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 && r.onRead != nil {
		r.onRead(int64(n))
	}
	return n, err
}
func (s *Store) put(ctx context.Context, d v1.Descriptor, open func() (io.ReadCloser, error), onRead func(int64)) (bool, error) {
	path, err := s.blobPath(d.Digest)
	if err != nil {
		return false, err
	}
	if d.Size < 0 {
		return false, errors.New("negative blob size")
	}
	verify := func(r io.Reader, w io.Writer) error {
		h := sha256.New()
		n, err := io.CopyBuffer(io.MultiWriter(w, h), io.LimitReader(contextReader{ctx, r}, d.Size), make([]byte, min(int64(1<<20), max(1, d.Size))))
		if err != nil {
			return err
		}
		if n != d.Size {
			return fmt.Errorf("blob size mismatch %s", d.Digest)
		}
		var extra [1]byte
		n2, err := io.ReadFull(contextReader{ctx, r}, extra[:])
		if err != nil && err != io.EOF {
			return fmt.Errorf("blob final read %s: %w", d.Digest, err)
		}
		if n2 != 0 || err != io.EOF {
			return fmt.Errorf("blob exceeds descriptor size: %s", d.Digest)
		}
		if hex.EncodeToString(h.Sum(nil)) != d.Digest.Hex {
			return fmt.Errorf("blob digest mismatch %s", d.Digest)
		}
		return nil
	}
	if info, e := os.Lstat(path); e == nil && !info.Mode().IsRegular() {
		return false, errors.New("本地 Blob 不是普通文件")
	} else if e != nil && !errors.Is(e, os.ErrNotExist) {
		return false, e
	}
	if f, e := os.Open(path); e == nil {
		err = verify(f, io.Discard)
		f.Close()
		if err == nil {
			return true, nil
		}
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return false, e
	}
	used, err := s.usedBytes()
	if err != nil {
		return false, err
	}
	if err = s.checkSpaceAt(used, d.Size); err != nil {
		return false, err
	}
	r, err := open()
	if err != nil {
		return false, err
	}
	defer r.Close()
	f, err := os.CreateTemp(filepath.Dir(path), ".partial-*")
	if err != nil {
		return false, err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = verify(countReader{r: r, onRead: onRead}, &quotaWriter{s: s, w: f, used: used}); err != nil {
		f.Close()
		return false, err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return false, err
	}
	if err = f.Close(); err != nil {
		return false, err
	}
	if err = ctx.Err(); err != nil {
		return false, err
	}
	return false, os.Rename(tmp, path)
}
func isIndex(t types.MediaType) bool {
	return t == types.OCIImageIndex || t == types.DockerManifestList
}
func isImage(t types.MediaType) bool {
	return t == types.OCIManifestSchema1 || t == types.DockerManifestSchema2
}

// Identical blob bytes may have different OCI/Docker media labels.
func compatibleDescriptor(a, b v1.Descriptor) bool {
	return a.Size == b.Size && isImage(a.MediaType) == isImage(b.MediaType) && isIndex(a.MediaType) == isIndex(b.MediaType)
}
func matches(p *v1.Platform, platform string) bool {
	if p == nil {
		return false
	}
	parts := strings.Split(platform, "/")
	return (len(parts) == 2 || len(parts) == 3) && p.OS == parts[0] && p.Architecture == parts[1] && (len(parts) == 2 || p.Variant == parts[2])
}
func verifyManifest(d v1.Descriptor, raw []byte) error {
	if len(raw) > maxManifest || int64(len(raw)) != d.Size {
		return errors.New("invalid manifest size")
	}
	if d.Digest.Algorithm != "sha256" || fmt.Sprintf("%x", sha256.Sum256(raw)) != d.Digest.Hex {
		return errors.New("manifest digest mismatch")
	}
	return nil
}

// Pull preserves the original root index for all platforms. A single platform
// stores its image; a comma-separated subset creates a new OCI index.
// A different digest for an existing local reference is a conflict.
func (s *Store) Pull(ctx context.Context, src Source, remoteRef, localRef, platform string, progress func(Progress)) (v1.Descriptor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := validateRef(localRef); err != nil {
		return v1.Descriptor{}, err
	}
	if platform == "" {
		platform = "all"
	}
	idx, err := s.readIndex()
	if err != nil {
		return v1.Descriptor{}, err
	}
	root, raw, err := src.Manifest(ctx, remoteRef)
	if err != nil {
		return v1.Descriptor{}, err
	}
	if err = verifyManifest(root, raw); err != nil {
		return v1.Descriptor{}, err
	}
	requested, err := parsePlatforms(platform)
	if err != nil {
		return v1.Descriptor{}, err
	}
	if len(requested) > 0 && isIndex(root.MediaType) {
		var index v1.IndexManifest
		if err = json.Unmarshal(raw, &index); err != nil {
			return v1.Descriptor{}, err
		}
		if index.SchemaVersion != 2 {
			return v1.Descriptor{}, errors.New("unsupported index schema")
		}
		selected, err := selectPlatforms(index.Manifests, requested)
		if err != nil {
			return v1.Descriptor{}, err
		}
		if len(selected) == 1 {
			expected := selected[0]
			root, raw, err = src.Manifest(ctx, expected.Digest.String())
			if err != nil {
				return v1.Descriptor{}, err
			}
			if root.Digest != expected.Digest || root.Size != expected.Size || root.MediaType != expected.MediaType {
				return v1.Descriptor{}, errors.New("child manifest descriptor mismatch")
			}
			root.Platform = expected.Platform
		} else {
			// The subset has its own digest, never masquerading as the original.
			subset := v1.IndexManifest{SchemaVersion: 2, MediaType: types.OCIImageIndex, Manifests: selected}
			raw, err = json.Marshal(subset)
			if err != nil {
				return v1.Descriptor{}, err
			}
			root = v1.Descriptor{MediaType: types.OCIImageIndex, Size: int64(len(raw)), Digest: v1.Hash{Algorithm: "sha256", Hex: fmt.Sprintf("%x", sha256.Sum256(raw))}}
		}
	} else if len(requested) > 1 {
		return v1.Descriptor{}, errors.New("single-platform source cannot satisfy multiple platforms")
	}
	if !isImage(root.MediaType) && !isIndex(root.MediaType) {
		return v1.Descriptor{}, errors.New("unsupported image manifest type")
	}
	for _, d := range idx.Manifests {
		if Ref(d) == localRef && d.Digest != root.Digest {
			return v1.Descriptor{}, errors.New("local reference already points to a different digest")
		}
	}
	plan, err := s.planPull(ctx, src, root, raw)
	if err != nil {
		return v1.Descriptor{}, err
	}
	done := map[v1.Hash]v1.Descriptor{}
	checkSeen := func(d v1.Descriptor) (bool, error) {
		if previous, ok := done[d.Digest]; ok {
			if !compatibleDescriptor(previous, d) {
				return false, fmt.Errorf("conflicting descriptor for %s", d.Digest)
			}
			return true, nil
		}
		return false, nil
	}
	emit := func(d v1.Descriptor, cached bool) {
		if progress != nil {
			progress(Progress{Digest: d.Digest.String(), Bytes: d.Size, Cached: cached, Manifest: isIndex(d.MediaType) || isImage(d.MediaType)})
		}
	}
	var walk func(v1.Descriptor, []byte, int) error
	walk = func(d v1.Descriptor, data []byte, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if depth > 32 {
			return errors.New("manifest nesting too deep")
		}
		if seen, err := checkSeen(d); err != nil || seen {
			return err
		}
		if err := verifyManifest(d, data); err != nil {
			return err
		}
		if isIndex(d.MediaType) {
			var index v1.IndexManifest
			if err := json.Unmarshal(data, &index); err != nil {
				return err
			}
			if index.SchemaVersion != 2 {
				return errors.New("unsupported index schema")
			}
			for _, child := range index.Manifests {
				if seen, err := checkSeen(child); err != nil {
					return err
				} else if seen {
					continue
				}
				childRaw, ok := plan.manifests[child.Digest]
				if !ok {
					return errors.New("manifest absent from pull plan")
				}
				if err = walk(child, childRaw, depth+1); err != nil {
					return err
				}
			}
		} else if isImage(d.MediaType) {
			var image v1.Manifest
			if err := json.Unmarshal(data, &image); err != nil {
				return err
			}
			if image.SchemaVersion != 2 {
				return errors.New("unsupported image schema")
			}
			if image.Config.Size > maxManifest {
				return errors.New("image config too large")
			}
			for _, blob := range append([]v1.Descriptor{image.Config}, image.Layers...) {
				if seen, err := checkSeen(blob); err != nil {
					return err
				} else if seen {
					continue
				}
				cached, err := s.pullBlob(ctx, src, blob, func(n int64) {
					if progress != nil {
						progress(Progress{Digest: blob.Digest.String(), Bytes: n})
					}
				})
				if err != nil {
					return err
				}
				done[blob.Digest] = blob
				if cached {
					emit(blob, true)
				}
			}
			{
				path, err := s.blobPath(image.Config.Digest)
				if err != nil {
					return err
				}
				if image.Config.Size > maxManifest {
					return errors.New("image config too large")
				}
				config, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				var parsed v1.ConfigFile
				if err = json.Unmarshal(config, &parsed); err != nil {
					return err
				}
				actual := &v1.Platform{OS: parsed.OS, Architecture: parsed.Architecture, Variant: parsed.Variant}
				match := false
				for _, p := range requested {
					if matches(actual, p) && (d.Platform == nil || matches(d.Platform, p)) {
						match = true
						break
					}
				}
				if len(requested) > 0 && (depth == 0 || d.Platform != nil) && !match {
					return fmt.Errorf("image config does not match requested platforms %s", platform)
				}
				if len(parsed.RootFS.DiffIDs) != len(image.Layers) && parsed.RootFS.Type == "layers" {
					return errors.New("image config layer count mismatch")
				}
			}
		} else {
			return fmt.Errorf("unsupported child manifest type %s", d.MediaType)
		}
		cached, err := s.put(ctx, d, func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }, nil)
		if err != nil {
			return err
		}
		done[d.Digest] = d
		emit(d, cached)
		return nil
	}
	if err = walk(root, raw, 0); err != nil {
		return v1.Descriptor{}, err
	}
	if err = ctx.Err(); err != nil {
		return v1.Descriptor{}, err
	}
	root = *root.DeepCopy()
	if root.Annotations == nil {
		root.Annotations = map[string]string{}
	}
	root.Annotations[refKey] = localRef
	for _, d := range idx.Manifests {
		if Ref(d) == localRef {
			return root, nil
		}
	}
	idx.Manifests = append(idx.Manifests, root)
	if err = s.writeIndex(idx); err != nil {
		return v1.Descriptor{}, err
	}
	return root, nil
}
