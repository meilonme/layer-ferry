package store

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
)

// Some Docker archive writers name config entries sha256:<digest>. Names are
// never extracted. Allow only that precise colon form, not drive paths or ADS.
func safeTarColon(n string) bool {
	for _, part := range strings.Split(n, "/") {
		if !strings.Contains(part, ":") {
			continue
		}
		if !strings.HasPrefix(part, "sha256:") {
			return false
		}
		hexPart := strings.TrimPrefix(part, "sha256:")
		if len(hexPart) != 64 {
			return false
		}
		if _, err := hex.DecodeString(hexPart); err != nil {
			return false
		}
	}
	return true
}

// Write the Docker archive manifest and compressed layer entries directly from
// verified CAS, closing every reader (the upstream tarball writer does not).
func (s *Store) exportDocker(ctx context.Context, roots []v1.Descriptor, out io.Writer) error {
	tw := tar.NewWriter(out)
	seen := map[string]bool{}
	add := func(n string, d v1.Descriptor) error {
		if seen[n] {
			return nil
		}
		seen[n] = true
		p, err := s.blobPath(d.Digest)
		if err != nil {
			return err
		}
		r, err := os.Open(p)
		if err != nil {
			return err
		}
		defer r.Close()
		if err = tw.WriteHeader(&tar.Header{Name: n, Mode: 0600, Size: d.Size, Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		_, err = io.Copy(tw, contextReader{ctx, r})
		return err
	}
	manifest := tarball.Manifest{}
	names := map[string]v1.Hash{}
	for _, root := range roots {
		if !isImage(root.MediaType) {
			return errors.New("Docker Archive 仅支持单平台镜像；多架构请导出 OCI Archive")
		}
		tag, err := name.NewTag(Ref(root))
		if err != nil {
			return err
		}
		canonical := tag.Name()
		if d, ok := names[canonical]; ok && d != root.Digest {
			return errors.New("导出名称冲突")
		}
		names[canonical] = root.Digest
		p, err := s.blobPath(root.Digest)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var im v1.Manifest
		if err = json.Unmarshal(raw, &im); err != nil {
			return err
		}
		entry := tarball.Descriptor{Config: im.Config.Digest.Hex + ".json", RepoTags: []string{Ref(root)}, Layers: []string{}}
		if err = add(entry.Config, im.Config); err != nil {
			return err
		}
		for _, l := range im.Layers {
			media := string(l.MediaType)
			suffix := ".tar"
			if strings.HasSuffix(media, ".gzip") || strings.HasSuffix(media, "+gzip") {
				suffix = ".tar.gz"
			} else if !strings.HasSuffix(media, ".tar") {
				return fmt.Errorf("Docker Archive 不支持层类型 %s，请使用 OCI Archive", media)
			}
			n := l.Digest.Hex + suffix
			if err = add(n, l); err != nil {
				return err
			}
			entry.Layers = append(entry.Layers, n)
		}
		manifest = append(manifest, entry)
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	if err = tw.WriteHeader(&tar.Header{Name: "manifest.json", Mode: 0600, Size: int64(len(raw)), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	if _, err = io.Copy(tw, bytes.NewReader(raw)); err != nil {
		return err
	}
	return tw.Close()
}
