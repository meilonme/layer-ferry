package registry

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"time"
)

const DefaultBodyIdleTimeout = 60 * time.Second

var idleTimeoutNanos atomic.Int64

func SetBodyIdleTimeout(timeout time.Duration) error {
	if timeout <= 0 {
		return errors.New("网络空闲超时必须大于零")
	}
	idleTimeoutNanos.Store(int64(timeout))
	return nil
}
func bodyIdleTimeout() time.Duration {
	if n := idleTimeoutNanos.Load(); n > 0 {
		return time.Duration(n)
	}
	return DefaultBodyIdleTimeout
}

type bodyIdleError struct{}

func (bodyIdleError) Error() string   { return "网络响应体读取超时：长时间未收到数据" }
func (bodyIdleError) Timeout() bool   { return true }
func (bodyIdleError) Temporary() bool { return true }

var ErrBodyIdleTimeout error = bodyIdleError{}

type idleTransport struct {
	base    http.RoundTripper
	timeout time.Duration
}

func (t idleTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(req.Context())
	resp, err := t.base.RoundTrip(req.WithContext(ctx))
	if err != nil {
		cancel(nil)
		return resp, err
	}
	if resp.Body == nil || resp.Body == http.NoBody {
		cancel(nil)
		return resp, nil
	}
	resp.Body = &idleBody{body: resp.Body, ctx: ctx, cancel: cancel, timeout: t.timeout}
	return resp, nil
}

type idleBody struct {
	body    io.ReadCloser
	ctx     context.Context
	cancel  context.CancelCauseFunc
	timeout time.Duration
}

func (b *idleBody) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if err := context.Cause(b.ctx); err != nil {
		return 0, err
	}
	// The timer is active only during a blocking Read. Time spent writing
	// to disk or processing a chunk does not count as network inactivity.
	fired := make(chan struct{})
	timer := time.AfterFunc(b.timeout, func() { b.cancel(ErrBodyIdleTimeout); close(fired) })
	n, err := b.body.Read(p)
	if !timer.Stop() {
		<-fired
	}
	if cause := context.Cause(b.ctx); cause != nil {
		return n, cause
	}
	return n, err
}
func (b *idleBody) Close() error {
	// Close the body before cancelling to preserve normal HTTP reuse.
	err := b.body.Close()
	b.cancel(nil)
	return err
}
