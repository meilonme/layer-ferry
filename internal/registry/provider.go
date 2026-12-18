package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

const (
	ProviderV2     = "registry"
	ProviderHarbor = "harbor"
	ProviderNexus  = "nexus"
	ProviderHub    = "dockerhub"
)

type CatalogOptions struct {
	Provider, APIAddress, Namespace string
	NameFilter                      string
}

func (o CatalogOptions) Validate() error {
	switch o.Provider {
	case "", ProviderV2:
		return nil
	case ProviderHarbor:
	case ProviderNexus:
		if strings.TrimSpace(o.Namespace) == "" {
			return errors.New("Nexus 需要指定 Docker 仓库名称")
		}
	case ProviderHub:
		if strings.TrimSpace(o.Namespace) == "" {
			return errors.New("Docker Hub 需要指定命名空间，如 library")
		}
		if strings.ContainsAny(o.Namespace, "/\\?#%: ") || o.Namespace == "." || o.Namespace == ".." {
			return errors.New("无效的 Docker Hub 命名空间")
		}
		if o.APIAddress != "" {
			return errors.New("Docker Hub 使用固定官方 API 地址")
		}
	default:
		return errors.New("未知仓库类型")
	}
	if o.APIAddress != "" {
		_, err := Endpoint(o.APIAddress)
		return err
	}
	return nil
}

// BrowseCatalog uses vendor REST APIs only for discovery. All image transfers
// and tag/manifest queries still use the configured Registry V2 client.
func (c *Client) NewCatalogPager(ctx context.Context, o CatalogOptions, cred Credentials) (*CatalogPager, error) {
	return c.NewCatalogPagerWithLimits(ctx, o, cred, PagerLimits{})
}

func (c *Client) NewCatalogPagerWithLimits(ctx context.Context, o CatalogOptions, cred Credentials, limits PagerLimits) (*CatalogPager, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	if o.Provider == "" || o.Provider == ProviderV2 {
		return c.newV2CatalogPager(ctx, limits)
	}
	address := o.APIAddress
	if address == "" {
		address = c.scheme + "://" + c.target.RegistryStr()
	}
	if o.Provider == ProviderHub {
		address = "https://hub.docker.com"
		cred = Credentials{}
	}
	u, err := Endpoint(address)
	if err != nil {
		return nil, err
	}
	if cred.Username != "" || cred.Password != "" {
		origin, err := Endpoint(c.scheme + "://" + c.target.RegistryStr())
		if err != nil {
			return nil, err
		}
		if u.Scheme != "https" || !sameOrigin(u, origin) {
			return nil, errors.New("REST API 凭据仅允许发送至同一 HTTPS origin")
		}
	}
	pager := &providerCatalogPager{client: c, options: o, credentials: cred, endpoint: u, seenRepositories: map[string]bool{}, seenNextURLs: map[string]bool{}, cursorSeen: map[string]bool{}}
	return &CatalogPager{limits: defaultPagerLimits(limits), next: pager.fetch}, nil
}

type providerCatalogPager struct {
	client      *Client
	options     CatalogOptions
	credentials Credentials
	endpoint    *url.URL
	page        int
	cursor      string
	nextURL     string
	seenRepositories map[string]bool
	seenNextURLs     map[string]bool
	cursorSeen       map[string]bool
	done        bool
}

func (p *providerCatalogPager) get(ctx context.Context, target *url.URL, out any) error {
	client := &http.Client{Transport: p.client.base, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if p.credentials.Username != "" || p.credentials.Password != "" {
		req.SetBasicAuth(p.credentials.Username, p.credentials.Password)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s API 返回 HTTP %d", p.options.Provider, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBrowseResponseBytes+1))
	if err != nil {
		return err
	}
	if int64(len(raw)) > maxBrowseResponseBytes {
		return errBrowseResponseTooLarge
	}
	return json.Unmarshal(raw, out)
}

func (p *providerCatalogPager) fetch(ctx context.Context) (CatalogPage, error) {
	if p.done {
		return CatalogPage{Done: true}, nil
	}
	nextPage := p.page + 1
	target := *p.endpoint
	q := url.Values{"page": {strconv.Itoa(nextPage)}, "page_size": {strconv.Itoa(BrowsePageSize)}}
	if p.nextURL != "" {
		next, err := url.Parse(p.nextURL)
		if err != nil || next.User != nil || !sameOrigin(next, p.endpoint) {
			return CatalogPage{}, errors.New("分页链接指向了不一致的 API origin")
		}
		target = *next
		q = nil
	}
	items := []string{}
	add := func(repo string) {
		if _, err := p.client.repository(repo); err == nil && !p.seenRepositories[repo] {
			p.seenRepositories[repo] = true
			items = append(items, repo)
		}
	}
	switch p.options.Provider {
	case ProviderHarbor:
		target.Path, target.RawPath, target.RawQuery = "/api/v2.0/repositories", "", q.Encode()
		var rows []struct{ Name string }
		if err := p.get(ctx, &target, &rows); err != nil {
			return CatalogPage{}, err
		}
		for _, row := range rows {
			add(row.Name)
		}
		p.page = nextPage
		p.done = len(rows) < BrowsePageSize || len(items) == 0
	case ProviderNexus:
		target.Path, target.RawPath = "/service/rest/v1/search", ""
		q = url.Values{"repository": {p.options.Namespace}, "format": {"docker"}}
		if p.cursor != "" {
			q.Set("continuationToken", p.cursor)
		}
		target.RawQuery = q.Encode()
		var result struct {
			Items             []struct{ Name, Format string }
			ContinuationToken string
		}
		if err := p.get(ctx, &target, &result); err != nil {
			return CatalogPage{}, err
		}
		for _, row := range result.Items {
			if row.Format == "" || row.Format == "docker" {
				add(row.Name)
			}
		}
		p.page = nextPage
		p.cursor = result.ContinuationToken
		p.done = p.cursor == ""
		if !p.done && p.cursorSeen[p.cursor] {
			return CatalogPage{}, errors.New("Nexus 分页令牌重复")
		}
		if !p.done {
			p.cursorSeen[p.cursor] = true
		}
	case ProviderHub:
		if p.nextURL == "" {
			if p.options.NameFilter != "" {
				q.Set("name", p.options.NameFilter)
			}
			target.Path, target.RawPath, target.RawQuery = "/v2/namespaces/"+p.options.Namespace+"/repositories", "", q.Encode()
		}
		var result struct {
			Results []struct{ Name, Namespace string }
			Next    string
		}
		if err := p.get(ctx, &target, &result); err != nil {
			return CatalogPage{}, err
		}
		for _, row := range result.Results {
			ns := row.Namespace
			if ns == "" {
				ns = p.options.Namespace
			}
			if ns == p.options.Namespace {
				add(ns + "/" + row.Name)
			}
		}
		if result.Next == "" {
			p.page = nextPage
			p.nextURL = ""
			p.done = true
		} else {
			next, err := url.Parse(result.Next)
			if err != nil {
				return CatalogPage{}, errors.New("Docker Hub 分页链接无效")
			}
			if !next.IsAbs() {
				next = p.endpoint.ResolveReference(next)
			}
			if next.User != nil || !sameOrigin(next, p.endpoint) {
				return CatalogPage{}, errors.New("Docker Hub 分页链接指向了不一致的 API origin")
			}
			nextStr := next.String()
			if p.seenNextURLs[nextStr] {
				return CatalogPage{}, errors.New("Docker Hub 分页链接重复")
			}
			p.seenNextURLs[nextStr] = true
			p.page = nextPage
			p.nextURL = nextStr
			p.done = false
		}
	default:
		return CatalogPage{}, errors.New("未知仓库类型")
	}
	return CatalogPage{Repositories: items, Done: p.done}, nil
}

func (c *Client) BrowseCatalog(ctx context.Context, o CatalogOptions, cred Credentials) ([]string, error) {
	pager, err := c.NewCatalogPager(ctx, o, cred)
	if err != nil {
		return nil, err
	}
	var repos []string
	for {
		page, err := pager.Next(ctx)
		if err != nil {
			return nil, err
		}
		repos = append(repos, page.Repositories...)
		if page.Done {
			break
		}
	}
	sort.Strings(repos)
	return repos, nil
}
