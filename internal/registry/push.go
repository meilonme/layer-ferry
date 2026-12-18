package registry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
)

type PushTarget struct {
	client    *Client
	ref       name.Tag
	overwrite bool
	expected  *string
}

func (c *Client) PushTarget(repo, tag string, overwrite bool) (*PushTarget, error) {
	src, err := c.ImageSource(repo)
	if err != nil {
		return nil, err
	}
	ref, err := name.NewTag(src.Reference(strings.TrimSpace(tag)), src.nameOptions()...)
	if err != nil {
		return nil, err
	}
	return &PushTarget{client: c, ref: ref, overwrite: overwrite}, nil
}

// RequirePrevious rejects a target changed since planning (best effort, not an atomic registry CAS).
func (t *PushTarget) RequirePrevious(digest string) {
	t.expected = &digest

}
func (t *PushTarget) check(ctx context.Context, digest v1.Hash) (bool, error) {
	d, err := remote.Head(t.ref, t.client.options(ctx)...)
	if err == nil {
		if d.Digest == digest {
			return true, nil
		}
		if t.expected != nil && d.Digest.String() != *t.expected {
			return false, errors.New("目标在预览后发生变化")
		}
		if !t.overwrite {
			return false, fmt.Errorf("目标 Tag 已存在且 Digest 不同: %s", d.Digest)
		}
		return false, nil
	}
	var e *transport.Error
	if errors.As(err, &e) && e.StatusCode == http.StatusNotFound {
		if t.expected != nil && *t.expected != "" {
			return false, errors.New("目标在预览后已被删除")
		}
		return false, nil
	}
	return false, err
}
func (t *PushTarget) write(ctx context.Context, digest v1.Hash, progress func(int64, int64), write func(...remote.Option) error) error {
	// Non-overwrite retries are safe: each attempt checks the target tag
	// again and stops if another writer has changed it. Overwrite requires
	// the caller's explicit confirmation, so do not automatically replay it.
	attempts := 3
	if t.overwrite {
		attempts = 1
	}
	return retryOperation(ctx, attempts, func() error { return t.writeOnce(ctx, digest, progress, write) })
}
func (t *PushTarget) writeOnce(ctx context.Context, digest v1.Hash, progress func(int64, int64), write func(...remote.Option) error) error {
	skip, err := t.check(ctx, digest)
	if err != nil || skip {
		return err
	}
	opts := append(
		t.client.options(ctx),
		remote.WithRetryBackoff(remote.Backoff{Steps: 1}),
		remote.WithRetryPredicate(func(error) bool { return false }),
	)
	if progress != nil {
		updates := make(chan v1.Update, 64)
		done := make(chan struct{})
		go func() {
			defer close(done)
			for u := range updates {
				progress(u.Complete, u.Total)
			}
		}()
		err = write(append(opts, remote.WithProgress(updates))...)
		<-done // go-containerregistry owns and closes the updates channel.
	} else {
		err = write(opts...)
	}
	if err != nil {
		return err
	}
	d, err := remote.Head(t.ref, t.client.options(ctx)...)
	if err != nil {
		return err
	}
	if d.Digest != digest {
		return errors.New("上传后目标 Digest 不匹配")
	}
	return nil
}
func (t *PushTarget) PushImage(ctx context.Context, img v1.Image, progress func(int64, int64)) error {
	d, err := img.Digest()
	if err != nil {
		return err
	}
	return t.write(ctx, d, progress, func(opts ...remote.Option) error { return remote.Write(t.ref, img, opts...) })
}
func (t *PushTarget) PushIndex(ctx context.Context, idx v1.ImageIndex, progress func(int64, int64)) error {
	d, err := idx.Digest()
	if err != nil {
		return err
	}
	return t.write(ctx, d, progress, func(opts ...remote.Option) error { return remote.WriteIndex(t.ref, idx, opts...) })
}
