package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
)

func defaultPagerLimits(limits PagerLimits) PagerLimits {
	if limits.MaxPages <= 0 {
		limits.MaxPages = MaxBrowsePages
	}
	if limits.MaxItems <= 0 {
		limits.MaxItems = MaxBrowseItems
	}
	return limits
}

type v2Pager struct {
	client     *Client
	origin     *url.URL
	scopes     []string
	rt         http.RoundTripper
	httpClient *http.Client
	nextURL    string
	seenURLs   map[string]bool
	done       bool
}

func newV2Pager(c *Client, path string, scopes []string) (*v2Pager, error) {
	origin := &url.URL{Scheme: c.scheme, Host: c.target.RegistryStr()}
	first := *origin
	first.Path = path
	first.RawQuery = url.Values{"n": {strconv.Itoa(BrowsePageSize)}}.Encode()
	start := first.String()
	return &v2Pager{
		client:   c,
		origin:   origin,
		scopes:   scopes,
		nextURL:  start,
		seenURLs: map[string]bool{start: true},
	}, nil
}

func (p *v2Pager) ensureClient(ctx context.Context) (*http.Client, error) {
	if p.httpClient != nil {
		return p.httpClient, nil
	}
	rt, err := transport.NewWithContext(ctx, p.client.target, p.client.auth, cappedResponseTransport{base: p.client.transport}, p.scopes)
	if err != nil {
		return nil, err
	}
	p.rt = rt
	p.httpClient = &http.Client{
		Transport: rt,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("重定向次数过多")
			}
			if req.URL.User != nil || !sameOrigin(req.URL, p.origin) {
				return errors.New("分页重定向指向了不一致的 API origin")
			}
			return nil
		},
	}
	return p.httpClient, nil
}

func (p *v2Pager) fetch(ctx context.Context, out any) (bool, error) {
	if p.done || p.nextURL == "" {
		p.done = true
		return true, nil
	}
	client, err := p.ensureClient(ctx)
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.nextURL, nil)
	if err != nil {
		return false, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if err := transport.CheckError(resp, http.StatusOK); err != nil {
		return false, err
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return false, err
	}
	rawLink, hasNext := parseNextLink(resp.Header.Values("Link"))
	if !hasNext {
		p.done = true
		p.nextURL = ""
		return true, nil
	}
	next, err := url.Parse(rawLink)
	if err != nil {
		return false, errors.New("分页链接无效")
	}
	next = resp.Request.URL.ResolveReference(next)
	if next.User != nil || !sameOrigin(next, p.origin) {
		return false, errors.New("分页链接指向了不一致的 API origin")
	}
	nextStr := next.String()
	if p.seenURLs[nextStr] {
		return false, errors.New("分页链接重复")
	}
	p.seenURLs[nextStr] = true
	p.nextURL = nextStr
	return false, nil
}

// parseNextLink extracts the target URI from RFC 8288 Link headers whose rel
// parameter contains "next".
func parseNextLink(headers []string) (string, bool) {
	for _, header := range headers {
		s := header
		for {
			start := strings.IndexByte(s, '<')
			if start < 0 {
				break
			}
			rest := s[start+1:]
			end := strings.IndexByte(rest, '>')
			if end < 0 {
				break
			}
			target := strings.TrimSpace(rest[:end])
			after := rest[end+1:]
			var params string
			if comma := findLinkSeparator(after); comma >= 0 {
				params = after[:comma]
				s = after[comma+1:]
			} else {
				params = after
				s = ""
			}
			if hasNextRel(params) && target != "" {
				return target, true
			}
			if s == "" {
				break
			}
		}
	}
	return "", false
}

func findLinkSeparator(s string) int {
	inQuotes := false
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && inQuotes {
			escaped = true
			continue
		}
		if ch == '"' {
			inQuotes = !inQuotes
			continue
		}
		if ch == ',' && !inQuotes {
			return i
		}
	}
	return -1
}

func hasNextRel(params string) bool {
	for _, part := range strings.Split(params, ";") {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(k), "rel") {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
			v = v[1 : len(v)-1]
		}
		for _, tok := range strings.Fields(v) {
			if strings.EqualFold(tok, "next") {
				return true
			}
		}
	}
	return false
}

func (c *Client) newV2CatalogPager(_ context.Context, limits PagerLimits) (*CatalogPager, error) {
	vp, err := newV2Pager(c, "/v2/_catalog", []string{c.target.Scope(transport.CatalogScope)})
	if err != nil {
		return nil, err
	}
	return &CatalogPager{limits: defaultPagerLimits(limits), next: func(ctx context.Context) (CatalogPage, error) {
		var body struct {
			Repositories []string `json:"repositories"`
		}
		done, err := vp.fetch(ctx, &body)
		if err != nil {
			return CatalogPage{}, err
		}
		return CatalogPage{Repositories: body.Repositories, Done: done}, nil
	}}, nil
}

func (c *Client) newV2TagPager(_ context.Context, repo string, limits PagerLimits) (*TagPager, error) {
	r, err := c.repository(repo)
	if err != nil {
		return nil, err
	}
	vp, err := newV2Pager(c, fmt.Sprintf("/v2/%s/tags/list", r.RepositoryStr()), []string{r.Scope(transport.PullScope)})
	if err != nil {
		return nil, err
	}
	return &TagPager{limits: defaultPagerLimits(limits), next: func(ctx context.Context) (TagPage, error) {
		var body struct {
			Tags []string `json:"tags"`
		}
		done, err := vp.fetch(ctx, &body)
		if err != nil {
			return TagPage{}, err
		}
		return TagPage{Tags: body.Tags, Done: done}, nil
	}}, nil
}
