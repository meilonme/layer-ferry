package registry

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/go-containerregistry/pkg/name"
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

// CopyTo pins the source by digest, not a mutable tag. Remote images and
// indexes expose lazy layer readers to the destination writer.
func (s *ImageSource) CopyTo(ctx context.Context, digest string, target *PushTarget, progress func(int64, int64)) error {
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
	if d.Digest.String() != digest {
		return errors.New("源镜像 Digest 不匹配")
	}
	switch {
	case d.MediaType.IsIndex():
		idx, err := d.ImageIndex()
		if err != nil {
			return err
		}
		return target.PushIndex(ctx, idx, progress)
	case d.MediaType.IsImage():
		img, err := d.Image()
		if err != nil {
			return err
		}
		return target.PushImage(ctx, img, progress)
	default:
		return fmt.Errorf("不支持同步的 Manifest 类型: %s", d.MediaType)
	}
}
