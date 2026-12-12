package registry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
)

// BlobFrom fetches a byte range from a digest-addressed blob. A server that
// ignores Range returns a full response and offset zero, never appended.
func (s *ImageSource) BlobFrom(ctx context.Context, d v1.Descriptor, offset int64) (io.ReadCloser, int64, error) {
	if offset < 0 || offset >= d.Size && offset != 0 {
		return nil, 0, errors.New("invalid blob offset")
	}
	tr, err := transport.NewWithContext(ctx, s.repo.Registry, s.client.auth, s.client.transport, []string{s.repo.Scope("pull")})
	if err != nil {
		return nil, 0, err
	}
	client := &http.Client{Transport: tr}
	u := url.URL{Scheme: s.client.scheme, Host: s.repo.RegistryStr(), Path: "/v2/" + s.repo.RepositoryStr() + "/blobs/" + d.Digest.String()}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	if offset > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(offset, 10)+"-")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	fail := func(e error) (io.ReadCloser, int64, error) { resp.Body.Close(); return nil, 0, e }
	if err = transport.CheckError(resp, http.StatusOK, http.StatusPartialContent); err != nil {
		return fail(err)
	}
	if resp.Uncompressed || (resp.Header.Get("Content-Encoding") != "" && resp.Header.Get("Content-Encoding") != "identity") {
		return fail(errors.New("unexpected blob content encoding"))
	}
	start := int64(0)
	if resp.StatusCode == http.StatusPartialContent {
		if offset == 0 || resp.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", offset, d.Size-1, d.Size) {
			return fail(errors.New("invalid blob Content-Range"))
		}
		start = offset
	}
	if resp.ContentLength >= 0 && resp.ContentLength != d.Size-start {
		return fail(errors.New("blob Content-Length mismatch"))
	}
	return resp.Body, start, nil
}
