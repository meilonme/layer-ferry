package registry

import (
	"context"
	"io"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

type ImageSource struct {
	client *Client
	repo   name.Repository
}

func (c *Client) ImageSource(repository string) (*ImageSource, error) {
	r, err := c.repository(repository)
	if err != nil {
		return nil, err
	}
	return &ImageSource{client: c, repo: r}, nil
}
func (s *ImageSource) Reference(tag string) string {
	return s.repo.Name() + ":" + strings.TrimSpace(tag)
}
func (s *ImageSource) nameOptions() []name.Option {
	opts := []name.Option{name.StrictValidation}
	if s.client.scheme == "http" {
		opts = append(opts, name.Insecure)
	}
	return opts
}
func (s *ImageSource) Manifest(ctx context.Context, ref string) (v1.Descriptor, []byte, error) {
	var r name.Reference
	var err error
	if strings.HasPrefix(ref, "sha256:") {
		r, err = name.NewDigest(s.repo.Name()+"@"+ref, s.nameOptions()...)
	} else {
		r, err = name.NewTag(s.Reference(ref), s.nameOptions()...)
	}
	if err != nil {
		return v1.Descriptor{}, nil, err
	}
	d, err := remote.Get(r, s.client.options(ctx)...)
	if err != nil {
		return v1.Descriptor{}, nil, err
	}
	expected := ""
	if strings.HasPrefix(ref, "sha256:") {
		expected = ref
	}
	computed, err := verifyRemoteManifest(d, expected)
	if err != nil {
		return v1.Descriptor{}, nil, err
	}
	desc := d.Descriptor
	desc.Digest = computed
	desc.Size = int64(len(d.Manifest))
	return desc, d.Manifest, nil
}
func (s *ImageSource) Blob(ctx context.Context, d v1.Descriptor) (io.ReadCloser, error) {
	ref, err := name.NewDigest(s.repo.Name()+"@"+d.Digest.String(), s.nameOptions()...)
	if err != nil {
		return nil, err
	}
	blob, err := remote.Layer(ref, s.client.options(ctx)...)
	if err != nil {
		return nil, err
	}
	return blob.Compressed()
}
