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
func (c *Client) BrowseCatalog(ctx context.Context, o CatalogOptions, cred Credentials) ([]string, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	if o.Provider == "" || o.Provider == ProviderV2 {
		return c.Catalog(ctx)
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
		if u.Scheme != "https" || !strings.EqualFold(u.Hostname(), origin.Hostname()) {
			return nil, errors.New("REST API 凭据仅允许发送至同一主机的 HTTPS 地址")
		}
	}
	// No redirects: never forward credentials to an unexpected origin.
	client := &http.Client{Transport: c.base, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string, q url.Values, out any) error {
		target := *u
		target.Path = path
		target.RawPath = ""
		target.RawQuery = q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		if cred.Username != "" || cred.Password != "" {
			req.SetBasicAuth(cred.Username, cred.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("%s API 返回 HTTP %d", o.Provider, resp.StatusCode)
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
		if err != nil {
			return err
		}
		if len(raw) > 8<<20 {
			return errors.New("目录响应过大")
		}
		return json.Unmarshal(raw, out)
	}
	found := map[string]bool{}
	add := func(repo string) {
		if _, err := c.repository(repo); err == nil {
			found[repo] = true
		}
	}
	const pageSize = 100
	// Hub only accepts public namespace listing here; private Hub access uses V2 by exact name.
	cursor := ""
	seen := map[string]bool{}
	done := false
	for page := 1; page <= 1000; page++ {
		q := url.Values{"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(pageSize)}}
		switch o.Provider {
		case ProviderHarbor:
			var rows []struct{ Name string }
			if err := get("/api/v2.0/repositories", q, &rows); err != nil {
				return nil, err
			}
			for _, r := range rows {
				add(r.Name)
			}
			done = len(rows) < pageSize
		case ProviderNexus:
			q = url.Values{"repository": {o.Namespace}, "format": {"docker"}}
			if cursor != "" {
				q.Set("continuationToken", cursor)
			}
			var result struct {
				Items             []struct{ Name, Format string }
				ContinuationToken string
			}
			if err := get("/service/rest/v1/search", q, &result); err != nil {
				return nil, err
			}
			for _, r := range result.Items {
				if r.Format == "" || r.Format == "docker" {
					add(r.Name)
				}
			}
			cursor = result.ContinuationToken
			done = cursor == ""
			if !done && seen[cursor] {
				return nil, errors.New("Nexus 分页令牌重复")
			}
			seen[cursor] = true
		case ProviderHub:
			if o.NameFilter != "" {
				q.Set("name", o.NameFilter)
			}
			var result struct {
				Results []struct{ Name, Namespace string }
				Next    string
			}
			if err := get("/v2/namespaces/"+o.Namespace+"/repositories", q, &result); err != nil {
				return nil, err
			}
			for _, r := range result.Results {
				ns := r.Namespace
				if ns == "" {
					ns = o.Namespace
				}
				if ns == o.Namespace {
					add(ns + "/" + r.Name)
				}
			}
			done = result.Next == ""
		}
		if done {
			break
		}
	}
	if !done {
		return nil, errors.New("目录超过分页上限，请缩小查询范围")
	}
	repos := make([]string, 0, len(found))
	for repo := range found {
		repos = append(repos, repo)
	}
	sort.Strings(repos)
	return repos, nil
}
