package registry

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

// Bound response header waits without a fixed total image transfer timeout.
var baseTransport = func() *http.Transport {
	tr := remote.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = 30 * time.Second
	return tr
}()

type Credentials struct{ Username, Password string }
type Client struct {
	target    name.Registry
	transport http.RoundTripper
	auth      authn.Authenticator
	base      http.RoundTripper
	scheme    string
}

// originTransport prevents the library's local-address HTTP fallback from
// silently downgrading a user-configured HTTPS registry. Explicit HTTP is
// allowed only for the configured origin, and never with supplied credentials.
type originTransport struct {
	base         http.RoundTripper
	host, scheme string
	trusted      []*url.URL
}

func effectivePort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if u.Scheme == "https" {
		return "443"
	}
	if u.Scheme == "http" {
		return "80"
	}
	return ""
}
func sameOrigin(a, b *url.URL) bool {
	return a.Scheme == b.Scheme && strings.EqualFold(a.Hostname(), b.Hostname()) && effectivePort(a) == effectivePort(b)
}
func (t originTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.User != nil {
		return nil, errors.New("request URL contains credentials")
	}
	origin := &url.URL{Scheme: t.scheme, Host: t.host}
	same := sameOrigin(origin, r.URL)
	if strings.EqualFold(r.URL.Host, t.host) && r.URL.Scheme != t.scheme {
		return nil, errors.New("registry scheme differs from configured scheme")
	}
	// A Bearer challenge may specify an arbitrary token realm. Never send
	// authorization or form credentials to an unapproved origin. Docker Hub
	// has a fixed, separate official token service.
	officialHubAuth := strings.EqualFold(origin.Hostname(), "registry-1.docker.io") && effectivePort(origin) == "443" && origin.Scheme == "https" && sameOrigin(r.URL, &url.URL{Scheme: "https", Host: "auth.docker.io"})
	trusted := false
	for _, u := range t.trusted {
		if sameOrigin(r.URL, u) {
			trusted = true
			break
		}
	}
	if !same && !officialHubAuth && !trusted && (r.Header.Get("Authorization") != "" || strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/x-www-form-urlencoded")) {
		return nil, errors.New("拒绝向未授权的外部认证服务发送凭据")
	}
	if r.URL.Scheme != "https" && !(r.URL.Scheme == "http" && t.scheme == "http" && same) {
		return nil, errors.New("insecure redirect or authentication endpoint rejected")
	}
	return t.base.RoundTrip(r)
}

type ClientOptions struct {
	CAFile         string
	TrustedOrigins string
}

func NewClient(address string, cred Credentials) (*Client, error) {
	return NewClientWithOptions(address, cred, ClientOptions{})
}

func NewClientWithOptions(address string, cred Credentials, config ClientOptions) (*Client, error) {
	u, err := Endpoint(address)
	if err != nil {
		return nil, err
	}
	if u.Scheme == "http" && (cred.Username != "" || cred.Password != "") {
		return nil, errors.New("HTTP 仓库不允许发送用户名和密码，请使用 HTTPS")
	}
	trusted, err := ParseTrustedOrigins(config.TrustedOrigins)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" && len(trusted) > 0 {
		return nil, errors.New("HTTP 仓库不能配置可信认证服务")
	}
	opts := []name.Option{name.StrictValidation}
	if u.Scheme == "http" {
		opts = append(opts, name.Insecure)
	}
	host := u.Host
	if IsDockerHub(address) {
		host = "registry-1.docker.io"
	}
	target, err := name.NewRegistry(host, opts...)
	if err != nil {
		return nil, err
	}
	var a authn.Authenticator = authn.Anonymous
	if cred.Username != "" || cred.Password != "" {
		a = &authn.Basic{Username: cred.Username, Password: cred.Password}
	}
	var base http.RoundTripper = baseTransport
	if config.CAFile != "" {
		if u.Scheme != "https" {
			return nil, errors.New("自定义 CA 仅适用于 HTTPS")
		}
		f, err := os.Open(config.CAFile)
		if err != nil {
			return nil, fmt.Errorf("打开 CA 文件: %w", err)
		}
		defer f.Close()
		pem, err := io.ReadAll(io.LimitReader(f, 4<<20+1))
		if err != nil {
			return nil, err
		}
		if len(pem) > 4<<20 {
			return nil, errors.New("CA 文件超过 4 MiB")
		}
		pool, err := x509.SystemCertPool()
		if err != nil {
			return nil, fmt.Errorf("加载系统 CA: %w", err)
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("CA 文件不含有效 PEM 证书")
		}
		clone := baseTransport.Clone()
		if clone.TLSClientConfig == nil {
			clone.TLSClientConfig = &tls.Config{}
		}
		clone.TLSClientConfig.RootCAs = pool
		clone.TLSClientConfig.MinVersion = tls.VersionTLS12
		base = clone
	}
	base = idleTransport{base: base, timeout: bodyIdleTimeout()}
	// Registry aliases may be normalized by name.NewRegistry.
	return &Client{target: target, transport: originTransport{base: base, host: target.RegistryStr(), scheme: u.Scheme, trusted: trusted}, auth: a, base: base, scheme: u.Scheme}, nil
}
func (c *Client) options(ctx context.Context) []remote.Option {
	return []remote.Option{remote.WithContext(ctx), remote.WithAuth(c.auth), remote.WithTransport(c.transport), remote.WithPageSize(100)}
}
func (c *Client) Catalog(ctx context.Context) ([]string, error) {
	repos, err := remote.Catalog(ctx, c.target, c.options(ctx)...)
	if err != nil {
		return nil, fmt.Errorf("镜像目录查询失败（仓库可能未开放 _catalog，可手动输入镜像名称）: %w", err)
	}
	sort.Strings(repos)
	return repos, nil
}
func (c *Client) repository(repo string) (name.Repository, error) {
	repo = NormalizeRepository(c.scheme+"://"+c.target.RegistryStr(), repo)
	if repo == "" || strings.Contains(repo, "@") || strings.Contains(repo, ":") || strings.HasPrefix(repo, "/") {
		return name.Repository{}, errors.New("请输入仓库内的镜像名称，不含主机、Tag 或 Digest")
	}
	opts := []name.Option{name.StrictValidation}
	if c.target.Scheme() == "http" {
		opts = append(opts, name.Insecure)
	}
	// Validate the repository path without allowing it to change the host.
	parsed, err := name.NewRepository(c.target.RegistryStr()+"/"+repo, opts...)
	if err != nil {
		return name.Repository{}, err
	}
	if parsed.RegistryStr() != c.target.RegistryStr() {
		return name.Repository{}, errors.New("repository registry mismatch")
	}
	return parsed, nil
}
func (c *Client) Tags(ctx context.Context, repo string) ([]string, error) {
	r, err := c.repository(repo)
	if err != nil {
		return nil, err
	}
	tags, err := remote.List(r, c.options(ctx)...)
	if err != nil {
		return nil, fmt.Errorf("Tag 查询失败: %w", err)
	}
	sort.Strings(tags)
	return tags, nil
}

type ManifestInfo struct {
	Digest, MediaType string
	Size              int64
	Raw               string
}

func (c *Client) Manifest(ctx context.Context, repo, tag string) (ManifestInfo, error) {
	r, err := c.repository(repo)
	if err != nil {
		return ManifestInfo{}, err
	}
	opts := []name.Option{name.StrictValidation}
	if c.target.Scheme() == "http" {
		opts = append(opts, name.Insecure)
	}
	ref, err := name.NewTag(r.Name()+":"+strings.TrimSpace(tag), opts...)
	if err != nil {
		return ManifestInfo{}, err
	}
	d, err := remote.Get(ref, c.options(ctx)...)
	if err != nil {
		return ManifestInfo{}, err
	}
	return ManifestInfo{Digest: d.Digest.String(), MediaType: string(d.MediaType), Size: d.Size, Raw: string(d.Manifest)}, nil
}
