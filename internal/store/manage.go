package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
)

func validateRef(ref string) error {
	if strings.TrimSpace(ref) != ref || ref == "" {
		return errors.New("请输入有效的本地镜像名称")
	}
	if _, err := name.NewTag(ref); err != nil {
		return fmt.Errorf("无效镜像名称: %w", err)
	}
	return nil
}

// Retag creates another reference, retaining the source reference and blobs.
func (s *Store) Retag(from, to string) error {
	if err := validateRef(to); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, err := s.readIndex()
	if err != nil {
		return err
	}
	var source *v1.Descriptor
	for _, d := range idx.Manifests {
		if Ref(d) == from {
			source = d.DeepCopy()
			break
		}
	}
	if source == nil {
		return errors.New("源镜像不存在")
	}
	for _, d := range idx.Manifests {
		if Ref(d) == to || equivalentTag(Ref(d), to) {
			return errors.New("Tag 重复：目标镜像引用已存在")
		}
	}
	if source.Annotations == nil {
		source.Annotations = map[string]string{}
	}
	source.Annotations[refKey] = to
	idx.Manifests = append(idx.Manifests, *source)
	return s.writeIndex(idx)
}

// Docker Hub aliases and shorthand spellings can identify the same tag.
func equivalentTag(a, b string) bool {
	x, e := name.NewTag(a)
	if e != nil {
		return false
	}
	y, e := name.NewTag(b)
	if e != nil {
		return false
	}
	key := func(t name.Tag) string {
		host := strings.ToLower(t.RegistryStr())
		repo := t.RepositoryStr()
		switch host {
		case "docker.io", "index.docker.io", "registry-1.docker.io":
			host = "registry-1.docker.io"
			if !strings.Contains(repo, "/") {
				repo = "library/" + repo
			}
		}
		return host + "/" + repo + ":" + t.TagStr()
	}
	return key(x) == key(y)
}

// Remove removes only the named reference. Data is freed separately by GC.
func (s *Store) Remove(ref string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, err := s.readIndex()
	if err != nil {
		return err
	}
	for i, d := range idx.Manifests {
		if Ref(d) == ref {
			idx.Manifests = append(idx.Manifests[:i], idx.Manifests[i+1:]...)
			if len(idx.Manifests) == 0 {
				idx.Manifests = []v1.Descriptor{}
			}
			return s.writeIndex(idx)
		}
	}
	return errors.New("本地镜像不存在")
}

type Detail struct {
	Reference, Digest, MediaType string
	Platforms                    []string
	BlobCount                    int
	Size                         int64
}
type GCResult struct {
	Blobs        int
	StagingFiles int
	Bytes        int64
}

// graph walks the local graph with strict manifest verification, aborting
// before any GC if a referenced manifest/blob is missing or malformed.
func (s *Store) graph(ctx context.Context, roots []v1.Descriptor) (map[v1.Hash]v1.Descriptor, []string, error) {
	marked := map[v1.Hash]v1.Descriptor{}
	expanded := map[v1.Hash]bool{}
	platforms := map[string]bool{}
	mark := func(d v1.Descriptor) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		path, err := s.blobPath(d.Digest)
		if err != nil {
			return err
		}
		if d.Size < 0 {
			return errors.New("negative descriptor size")
		}
		if old, ok := marked[d.Digest]; ok && !compatibleDescriptor(old, d) {
			return errors.New("conflicting descriptor sizes or structural types")
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() != d.Size {
			return fmt.Errorf("invalid or missing referenced blob %s", d.Digest)
		}
		marked[d.Digest] = d
		return nil
	}
	var walk func(v1.Descriptor, int) error
	walk = func(d v1.Descriptor, depth int) error {
		if depth > 32 {
			return errors.New("manifest nesting too deep")
		}
		if err := mark(d); err != nil {
			return err
		}
		if expanded[d.Digest] {
			return nil
		}
		expanded[d.Digest] = true
		if d.Size > maxManifest {
			return errors.New("manifest too large")
		}
		path, _ := s.blobPath(d.Digest)
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err = verifyManifest(d, raw); err != nil {
			return err
		}
		if isIndex(d.MediaType) {
			var idx v1.IndexManifest
			if err = json.Unmarshal(raw, &idx); err != nil {
				return err
			}
			if idx.SchemaVersion != 2 {
				return errors.New("unsupported index schema")
			}
			for _, child := range idx.Manifests {
				if err = walk(child, depth+1); err != nil {
					return err
				}
			}
		} else if isImage(d.MediaType) {
			var im v1.Manifest
			if err = json.Unmarshal(raw, &im); err != nil {
				return err
			}
			if im.SchemaVersion != 2 {
				return errors.New("unsupported image schema")
			}
			for _, blob := range append([]v1.Descriptor{im.Config}, im.Layers...) {
				if err = mark(blob); err != nil {
					return err
				}
			}
			if im.Config.Size > maxManifest {
				return errors.New("config too large")
			}
			cp, _ := s.blobPath(im.Config.Digest)
			conf, err := os.ReadFile(cp)
			if err != nil {
				return err
			}
			if err = verifyManifest(im.Config, conf); err != nil {
				return err
			}
			var cfg v1.ConfigFile
			if err = json.Unmarshal(conf, &cfg); err != nil {
				return err
			}
			if cfg.OS != "" && cfg.Architecture != "" {
				platform := cfg.OS + "/" + cfg.Architecture
				if cfg.Variant != "" {
					platform += "/" + cfg.Variant
				}
				platforms[platform] = true
			}
		} else {
			return fmt.Errorf("unsupported manifest type %s", d.MediaType)
		}
		return nil
	}
	for _, d := range roots {
		if err := walk(d, 0); err != nil {
			return nil, nil, err
		}
	}
	list := make([]string, 0, len(platforms))
	for p := range platforms {
		list = append(list, p)
	}
	sort.Strings(list)
	return marked, list, nil
}

func (s *Store) Details(ctx context.Context, ref string) (Detail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, err := s.readIndex()
	if err != nil {
		return Detail{}, err
	}
	for _, d := range idx.Manifests {
		if Ref(d) == ref {
			marked, platforms, err := s.graph(ctx, []v1.Descriptor{d})
			if err != nil {
				return Detail{}, err
			}
			info := Detail{Reference: ref, Digest: d.Digest.String(), MediaType: string(d.MediaType), Platforms: platforms, BlobCount: len(marked)}
			for _, v := range marked {
				info.Size += v.Size
			}
			return info, nil
		}
	}
	return Detail{}, errors.New("本地镜像不存在")
}

// GC explicitly removes only unreferenced regular files with valid SHA256
// names. An invalid live graph prevents all deletion. The store lock protects
// active pulls and other mutations for this whole operation.
func (s *Store) GC(ctx context.Context, dryRun bool) (GCResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, err := s.readIndex()
	if err != nil {
		return GCResult{}, err
	}
	// Verify all live blob hashes before removing any orphan, not just sizes.
	marked, err := s.verifyGraph(ctx, idx.Manifests)
	if err != nil {
		return GCResult{}, err
	}
	dir := filepath.Join(s.dir, "blobs", "sha256")
	files, err := os.ReadDir(dir)
	if err != nil {
		return GCResult{}, err
	}
	var result GCResult
	for _, file := range files {
		if err = ctx.Err(); err != nil {
			return result, err
		}
		h := v1.Hash{Algorithm: "sha256", Hex: file.Name()}
		path, err := s.blobPath(h)
		if err != nil {
			continue
		}
		if _, ok := marked[h]; ok {
			continue
		}
		info, err := file.Info()
		if err != nil {
			return result, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if !dryRun {
			if err = os.Remove(path); err != nil {
				return result, err
			}
		}
		result.Blobs++
		result.Bytes += info.Size()
	}
	if err = s.gcStaging(ctx, dryRun, &result); err != nil {
		return result, err
	}
	return result, nil
}
