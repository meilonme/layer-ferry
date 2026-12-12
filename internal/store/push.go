package store

import (
	"context"
	"errors"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/layout"
)

// PushTarget isolates the store from transport details. The lock keeps all
// referenced blobs available until the upload finishes.
type PushTarget interface {
	PushImage(context.Context, v1.Image, func(int64, int64)) error
	PushIndex(context.Context, v1.ImageIndex, func(int64, int64)) error
}

func (s *Store) Push(ctx context.Context, ref string, target PushTarget, progress func(int64, int64)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	roots, err := s.roots([]string{ref})
	if err != nil {
		return err
	}
	if _, err = s.verifyGraph(ctx, roots); err != nil {
		return err
	}
	l, err := layout.FromPath(s.dir)
	if err != nil {
		return err
	}
	d := roots[0]
	if isImage(d.MediaType) {
		im, err := l.Image(d.Digest)
		if err != nil {
			return err
		}
		return target.PushImage(ctx, im, progress)
	}
	if isIndex(d.MediaType) {
		root, err := l.ImageIndex()
		if err != nil {
			return err
		}
		idx, err := root.ImageIndex(d.Digest)
		if err != nil {
			return err
		}
		return target.PushIndex(ctx, idx, progress)
	}
	return errors.New("unsupported local manifest")
}
