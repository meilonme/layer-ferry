package registry

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"net/http"
	"strings"
)

func (c *Client) Inspect(ctx context.Context, repo, tag string) (string, bool, error) {
	t, err := c.PushTarget(repo, tag, false)
	if err != nil {
		return "", false, err
	}
	d, err := remote.Head(t.ref, c.options(ctx)...)
	if err == nil {
		return d.Digest.String(), true, nil
	}
	var e *transport.Error
	if errors.As(err, &e) && e.StatusCode == http.StatusNotFound {
		return "", false, nil
	}
	return "", false, err
}

func rejectImageURLs(img v1.Image) error {
	m, err := img.Manifest()
	if err != nil {
		return err
	}
	if len(m.Config.URLs) > 0 {
		return errors.New("拒绝包含外部 URL 的镜像配置")
	}
	for _, l := range m.Layers {
		if len(l.URLs) > 0 {
			return errors.New("拒绝包含外部 URL 的镜像层")
		}
	}
	return nil
}

func rejectIndexURLs(idx v1.ImageIndex, depth int, seen map[v1.Hash]bool) error {
	if depth > 32 {
		return errors.New("镜像索引嵌套过深")
	}
	im, err := idx.IndexManifest()
	if err != nil {
		return err
	}
	for _, desc := range im.Manifests {
		if len(desc.URLs) > 0 {
			return errors.New("拒绝包含外部 URL 的子 Manifest")
		}
		if seen[desc.Digest] {
			continue
		}
		seen[desc.Digest] = true
		if len(seen) > 1000 {
			return errors.New("镜像索引包含过多子 Manifest")
		}
		switch {
		case desc.MediaType.IsIndex():
			child, err := idx.ImageIndex(desc.Digest)
			if err != nil {
				return err
			}
			if err := rejectIndexURLs(child, depth+1, seen); err != nil {
				return err
			}
		case desc.MediaType.IsImage():
			child, err := idx.Image(desc.Digest)
			if err != nil {
				return err
			}
			if err := rejectImageURLs(child); err != nil {
				return err
			}
		}
	}
	return nil
}

// CopyTo pins the source by digest, not a mutable tag. Remote images and
// indexes expose lazy layer readers to the destination writer.
func (s *ImageSource) CopyTo(ctx context.Context, digest string, target *PushTarget, progress func(int64, int64)) error {
	if target == nil {
		return errors.New("目标仓库未配置")
	}
	if !strings.HasPrefix(digest, "sha256:") {
		return errors.New("需要 SHA256 摘要")
	}
	ref, err := name.NewDigest(s.repo.Name()+"@"+digest, s.nameOptions()...)
	if err != nil {
		return err
	}
	d, err := remote.Get(ref, s.client.options(ctx)...)
	if err != nil {
		return err
	}
	if _, err := verifyRemoteManifest(d, digest); err != nil {
		return errors.New("源镜像 Digest 不匹配")
	}
	switch {
	case d.MediaType.IsIndex():
		idx, err := d.ImageIndex()
		if err != nil {
			return err
		}
		if err := rejectIndexURLs(idx, 0, map[v1.Hash]bool{}); err != nil {
			return err
		}
		return target.PushIndex(ctx, idx, progress)
	case d.MediaType.IsImage():
		img, err := d.Image()
		if err != nil {
			return err
		}
		if err := rejectImageURLs(img); err != nil {
			return err
		}
		return target.PushImage(ctx, img, progress)
	default:
		return fmt.Errorf("不支持同步的 Manifest 类型: %s", d.MediaType)
	}
}
