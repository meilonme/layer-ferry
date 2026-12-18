package store

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

const MaxArchiveBytes int64 = 64 << 30
const MaxArchiveEntries = 100000

type ArchiveFormat string

const (
	DockerArchive ArchiveFormat = "docker"
	OCIArchive    ArchiveFormat = "oci"
)

func (s *Store) roots(refs []string) ([]v1.Descriptor, error) {
	idx, err := s.readIndex()
	if err != nil {
		return nil, err
	}
	if len(refs) == 0 {
		return nil, errors.New("请选择至少一个镜像")
	}
	roots := []v1.Descriptor{}
	seen := map[string]bool{}
	for _, ref := range refs {
		if seen[ref] {
			continue
		}
		seen[ref] = true
		found := false
		for _, d := range idx.Manifests {
			if Ref(d) == ref {
				roots = append(roots, d)
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("镜像不存在: %s", ref)
		}
	}
	return roots, nil
}
func (s *Store) verifyGraph(ctx context.Context, roots []v1.Descriptor) (map[v1.Hash]v1.Descriptor, error) {
	marked, _, err := s.graph(ctx, roots)
	if err != nil {
		return nil, err
	}
	for _, d := range marked {
		_, err = s.put(ctx, d, func() (io.ReadCloser, error) { return nil, fmt.Errorf("本地 Blob 校验失败: %s", d.Digest) }, nil)
		if err != nil {
			return nil, err
		}
	}
	return marked, nil
}
func (s *Store) archiveDestination(filename string) (string, error) {
	if strings.TrimSpace(filename) == "" {
		return "", errors.New("请输入导出路径")
	}
	abs, err := filepath.Abs(filename)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(s.dir)
	if err != nil {
		return "", err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", err
	}
	target := filepath.Join(parent, filepath.Base(abs))
	a, b := root, target
	if runtime.GOOS == "windows" {
		a, b = strings.ToLower(a), strings.ToLower(b)
	}
	rel, err := filepath.Rel(a, b)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("不能导出到内部镜像存储目录")
	}
	return target, nil
}

// Export builds a temporary archive in the destination directory and publishes
// without replacing an existing file. OCI exports keep the original digests.
func (s *Store) Export(ctx context.Context, refs []string, filename string, format ArchiveFormat, compressed bool, onBytes func(int64)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	roots, err := s.roots(refs)
	if err != nil {
		return err
	}
	target, err := s.archiveDestination(filename)
	if err != nil {
		return err
	}
	if _, err = os.Lstat(target); err == nil {
		return errors.New("导出文件已存在，不覆盖")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	marked, err := s.verifyGraph(ctx, roots)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".docker-ui-export-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	defer f.Close()
	var out io.Writer = progressWriter{ctx: ctx, w: f, onBytes: onBytes}
	var gz *gzip.Writer
	if compressed {
		gz = gzip.NewWriter(out)
		out = gz
	}
	switch format {
	case OCIArchive:
		tw := tar.NewWriter(out)
		add := func(n string, size int64, r io.Reader) error {
			if err := tw.WriteHeader(&tar.Header{Name: n, Mode: 0600, Size: size, Typeflag: tar.TypeReg}); err != nil {
				return err
			}
			_, err := io.Copy(tw, contextReader{ctx, r})
			return err
		}
		meta, _ := json.Marshal(v1.IndexManifest{SchemaVersion: 2, MediaType: types.OCIImageIndex, Manifests: roots})
		layoutJSON := []byte(`{"imageLayoutVersion":"1.0.0"}`)
		if err = add("oci-layout", int64(len(layoutJSON)), bytes.NewReader(layoutJSON)); err != nil {
			return err
		}
		if err = add("index.json", int64(len(meta)), bytes.NewReader(meta)); err != nil {
			return err
		}
		hashes := make([]string, 0, len(marked))
		for h := range marked {
			hashes = append(hashes, h.Hex)
		}
		sort.Strings(hashes)
		for _, hex := range hashes {
			d := marked[v1.Hash{Algorithm: "sha256", Hex: hex}]
			fp, err := s.blobPath(d.Digest)
			if err != nil {
				return err
			}
			in, err := os.Open(fp)
			if err != nil {
				return err
			}
			err = add("blobs/sha256/"+hex, d.Size, in)
			in.Close()
			if err != nil {
				return err
			}
		}
		if err = tw.Close(); err != nil {
			return err
		}
	case DockerArchive:
		if err = s.exportDocker(ctx, roots, out); err != nil {
			return err
		}
	default:
		return errors.New("未知归档格式")
	}
	if gz != nil {
		if err = gz.Close(); err != nil {
			return err
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = publishArchive(tmp, target); err != nil {
		return fmt.Errorf("发布归档失败（目标必须不存在）: %w", err)
	}
	return nil
}

type progressWriter struct {
	ctx     context.Context
	w       io.Writer
	onBytes func(int64)
}

func (w progressWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := w.w.Write(p)
	if n > 0 && w.onBytes != nil {
		w.onBytes(int64(n))
	}
	return n, err
}

// Spool and validate the tar without extracting attacker-selected paths.
// The only files written are temporary archives and digest-addressed blobs.
func (s *Store) Import(ctx context.Context, filename string, onBytes func(int64)) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, err := s.readIndex()
	if err != nil {
		return nil, err
	}
	input, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer input.Close()
	br := bufio.NewReader(input)
	magic, _ := br.Peek(2)
	var reader io.Reader = br
	if len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		gz, err := gzip.NewReader(br)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		reader = gz
	}
	used, err := s.usedBytes()
	if err != nil {
		return nil, err
	}
	if err = s.checkSpaceAt(used, 0); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(s.dir, ".import-*.tar")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	n, err := io.CopyBuffer(progressWriter{ctx: ctx, w: &quotaWriter{s: s, w: tmp, used: used}, onBytes: onBytes}, io.LimitReader(contextReader{ctx, reader}, MaxArchiveBytes+1), make([]byte, 1<<20))
	if err != nil {
		return nil, err
	}
	if n > MaxArchiveBytes {
		return nil, errors.New("归档解压后超过 64 GiB 上限")
	}
	if err = tmp.Close(); err != nil {
		return nil, err
	}
	entries, err := scanTar(ctx, tmp.Name())
	if err != nil {
		return nil, err
	}
	var roots []v1.Descriptor
	_, hasLayout := entries["oci-layout"]
	_, hasIndex := entries["index.json"]
	_, hasDocker := entries["manifest.json"]
	if hasLayout && hasIndex {
		roots, err = s.importOCI(ctx, tmp.Name())
	} else if hasDocker {
		roots, err = s.importDocker(ctx, tmp.Name(), entries)
	} else {
		return nil, errors.New("未识别 Docker Archive 或 OCI Archive")
	}
	if err != nil {
		return nil, err
	}
	if len(roots) == 0 {
		return nil, errors.New("归档中没有可导入的镜像")
	}
	marked, err := s.verifyGraph(ctx, roots)
	if err != nil {
		return nil, err
	}
	if hasLayout && hasIndex {
		for h := range marked {
			if _, ok := entries["blobs/sha256/"+h.Hex]; !ok {
				return nil, fmt.Errorf("OCI Archive 缺少 Blob %s", h)
			}
		}
	}
	existing := map[string]v1.Hash{}
	for _, d := range idx.Manifests {
		existing[Ref(d)] = d.Digest
	}
	imported := []string{}
	for _, d := range roots {
		ref := Ref(d)
		if err = validateRef(ref); err != nil {
			return nil, err
		}
		if h, ok := existing[ref]; ok {
			if h != d.Digest {
				return nil, fmt.Errorf("本地名称冲突: %s", ref)
			}
			continue
		}
		existing[ref] = d.Digest
		idx.Manifests = append(idx.Manifests, d)
		imported = append(imported, ref)
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if len(imported) > 0 {
		if err = s.writeIndex(idx); err != nil {
			return nil, err
		}
	}
	return imported, nil
}

func scanTar(ctx context.Context, filename string) (map[string]int64, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tr := tar.NewReader(contextReader{ctx, f})
	entries := map[string]int64{}
	var logicalBytes int64
	for i := 0; ; i++ {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if i >= MaxArchiveEntries {
			return nil, errors.New("归档文件数量过多")
		}
		for k := range h.PAXRecords {
			if strings.HasPrefix(k, "GNU.sparse.") {
				return nil, errors.New("不支持稀疏 TAR 条目")
			}
		}
		if h.Typeflag == tar.TypeDir {
			n := strings.TrimSuffix(h.Name, "/")
			if n == "" || strings.ContainsAny(n, "\\\x00") || !safeTarColon(n) || path.IsAbs(n) || path.Clean(n) != n || n == ".." || strings.HasPrefix(n, "../") {
				return nil, fmt.Errorf("不安全的 TAR 路径: %q", h.Name)
			}
			continue
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeRegA {
			return nil, errors.New("归档包含不支持的链接或特殊文件")
		}
		n := h.Name
		if n == "" || n == "." || strings.HasSuffix(n, "/") || strings.ContainsAny(n, "\\\x00") || !safeTarColon(n) || path.IsAbs(n) || path.Clean(n) != n || n == ".." || strings.HasPrefix(n, "../") {
			return nil, fmt.Errorf("不安全的 TAR 路径: %q", h.Name)
		}
		if _, ok := entries[n]; ok {
			return nil, fmt.Errorf("归档包含重复文件: %s", n)
		}
		if h.Size < 0 || h.Size > MaxArchiveBytes-logicalBytes {
			return nil, errors.New("归档内容超过大小限制")
		}
		entries[n] = h.Size
		if (n == "manifest.json" || n == "index.json" || n == "oci-layout") && h.Size > maxManifest {
			return nil, errors.New("归档元数据过大")
		}
		copied, err := io.Copy(io.Discard, io.LimitReader(tr, MaxArchiveBytes-logicalBytes+1))
		if err != nil {
			return nil, err
		}
		if copied > MaxArchiveBytes-logicalBytes || copied != h.Size {
			return nil, errors.New("归档内容超过大小限制")
		}
		logicalBytes += copied
	}
	return entries, nil
}

func (s *Store) importOCI(ctx context.Context, filename string) ([]v1.Descriptor, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tr := tar.NewReader(contextReader{ctx, f})
	var idx v1.IndexManifest
	var version struct{ ImageLayoutVersion string }
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		switch h.Name {
		case "oci-layout":
			if err = json.NewDecoder(tr).Decode(&version); err != nil {
				return nil, err
			}
		case "index.json":
			if err = json.NewDecoder(tr).Decode(&idx); err != nil {
				return nil, err
			}
		default:
			if strings.HasPrefix(h.Name, "blobs/sha256/") {
				digest := strings.TrimPrefix(h.Name, "blobs/sha256/")
				d := v1.Descriptor{Digest: v1.Hash{Algorithm: "sha256", Hex: digest}, Size: h.Size}
				cached, err := s.put(ctx, d, func() (io.ReadCloser, error) { return io.NopCloser(tr), nil }, nil)
				if err != nil {
					return nil, err
				}
				if cached {
					hash := sha256.New()
					n, err := io.Copy(hash, tr)
					if err != nil {
						return nil, err
					}
					if n != d.Size || fmt.Sprintf("%x", hash.Sum(nil)) != digest {
						return nil, errors.New("归档 Blob 校验失败")
					}
				}
			}
		}
	}
	if version.ImageLayoutVersion != "1.0.0" || idx.SchemaVersion != 2 {
		return nil, errors.New("OCI Archive 版本无效")
	}
	return idx.Manifests, nil
}

func (s *Store) importDocker(ctx context.Context, filename string, entries map[string]int64) ([]v1.Descriptor, error) {
	opener := func() (io.ReadCloser, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		f, err := os.Open(filename)
		if err != nil {
			return nil, err
		}
		return archiveContextFile{File: f, ctx: ctx}, nil
	}
	manifest, err := tarball.LoadManifest(opener)
	if err != nil {
		return nil, err
	}
	roots := []v1.Descriptor{}
	seenTags := map[string]bool{}
	layerNames := map[string]bool{}
	for _, entry := range manifest {
		if n, ok := entries[entry.Config]; !ok || n > maxManifest {
			return nil, errors.New("归档 Config 缺失或过大")
		}
		for _, layer := range entry.Layers {
			if _, ok := entries[layer]; !ok {
				return nil, fmt.Errorf("归档缺少 Layer %s", layer)
			}
			layerNames[layer] = true
		}
		for _, ref := range entry.RepoTags {
			tag, err := name.NewTag(ref)
			if err != nil {
				return nil, err
			}
			if seenTags[tag.Name()] {
				return nil, fmt.Errorf("归档包含重复镜像 Tag: %s", ref)
			}
			seenTags[tag.Name()] = true
		}
	}
	if err = preflightDockerLayers(ctx, filename, layerNames, MaxArchiveBytes); err != nil {
		return nil, err
	}
	for _, entry := range manifest {
		if len(entry.RepoTags) == 0 {
			return nil, errors.New("Docker Archive 包含无 Tag 镜像，暂不支持自动命名")
		}
		for _, ref := range entry.RepoTags {
			if err = ctx.Err(); err != nil {
				return nil, err
			}
			tag, err := name.NewTag(ref)
			if err != nil {
				return nil, err
			}
			img, err := tarball.Image(opener, &tag)
			if err != nil {
				return nil, err
			}
			raw, err := img.RawManifest()
			if err != nil {
				return nil, err
			}
			var im v1.Manifest
			if err = json.Unmarshal(raw, &im); err != nil {
				return nil, err
			}
			cfg, err := img.RawConfigFile()
			if err != nil {
				return nil, err
			}
			if _, err = s.put(ctx, im.Config, func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(cfg)), nil }, nil); err != nil {
				return nil, err
			}
			layers, err := img.Layers()
			if err != nil {
				return nil, err
			}
			config, err := img.ConfigFile()
			if err != nil {
				return nil, err
			}
			if len(layers) != len(im.Layers) || len(layers) != len(config.RootFS.DiffIDs) {
				return nil, errors.New("Docker Archive layer 数量不匹配")
			}
			for i, l := range layers {
				uncompressed, err := l.Uncompressed()
				if err != nil {
					return nil, err
				}
				hash := sha256.New()
				n, err := io.Copy(hash, io.LimitReader(contextReader{ctx, uncompressed}, MaxArchiveBytes+1))
				uncompressed.Close()
				if err != nil {
					return nil, err
				}
				if n > MaxArchiveBytes || config.RootFS.DiffIDs[i].String() != fmt.Sprintf("sha256:%x", hash.Sum(nil)) {
					return nil, errors.New("Docker Archive DiffID 校验失败或层超过限制")
				}
				if _, err = s.put(ctx, im.Layers[i], l.Compressed, nil); err != nil {
					return nil, err
				}
			}
			media, err := img.MediaType()
			if err != nil {
				return nil, err
			}
			d := v1.Descriptor{Digest: v1.Hash{Algorithm: "sha256", Hex: fmt.Sprintf("%x", sha256.Sum256(raw))}, Size: int64(len(raw)), MediaType: media, Annotations: map[string]string{refKey: ref}}
			if _, err = s.put(ctx, d, func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(raw)), nil }, nil); err != nil {
				return nil, err
			}
			roots = append(roots, d)
		}
	}
	return roots, nil
}
