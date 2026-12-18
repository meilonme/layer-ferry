package main

import (
	"context"
	"errors"
	"fmt"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"net/url"
	"sort"
	"strings"
)

type imageQuery struct {
	Base, Path, Tag string
	ExplicitScheme  bool
}

func parseImageQuery(input string, mounts []database.Registry) (imageQuery, error) {
	var q imageQuery
	input = strings.TrimSpace(input)
	if input == "" {
		return q, nil
	}
	if strings.ContainsAny(input, " \t\r\n\\?#@%") {
		return q, errors.New("请输入镜像路径或 [仓库地址/]镜像路径[:Tag]，不支持 URL 查询、凭据或 Digest")
	}
	if strings.Contains(input, "://") {
		u, err := url.Parse(input)
		if err != nil || u.User != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return q, errors.New("无效的仓库地址")
		}
		q.Base = u.Scheme + "://" + u.Host
		q.ExplicitScheme = true
		input = strings.TrimPrefix(u.Path, "/")
	} else if first, rest, ok := strings.Cut(input, "/"); ok {
		explicit := strings.ContainsAny(first, ".:[]") || strings.EqualFold(first, "localhost")
		for _, r := range mounts {
			u, e := registry.Endpoint(r.Address)
			if e == nil && strings.EqualFold(u.Host, first) {
				explicit = true
				break
			}
		}
		if explicit {
			q.Base = first
			input = rest
		}
	}
	if q.Base != "" {
		if _, err := registry.Endpoint(q.Base); err != nil {
			return q, errors.New("无效的仓库地址")
		}
	}
	if i := strings.LastIndex(input, ":"); i >= 0 {
		if i < strings.LastIndex(input, "/") {
			return q, errors.New("无效镜像路径")
		}
		q.Tag = input[i+1:]
		input = input[:i]
		if q.Tag == "" || strings.ContainsAny(q.Tag, ":/") {
			return q, errors.New("Tag 格式无效")
		}
	}
	q.Path = strings.TrimSpace(input)
	if q.Path == "" || strings.HasPrefix(q.Path, "/") || strings.Contains(q.Path, "//") || strings.Contains(q.Path, ":") {
		return q, errors.New("请输入镜像路径")
	}
	for _, part := range strings.Split(q.Path, "/") {
		if part == "." || part == ".." {
			return q, errors.New("无效镜像路径")
		}
	}
	for _, r := range q.Path {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune("._-/", r)) {
			return q, errors.New("镜像路径仅支持小写字母、数字及 . _ - /")
		}
	}
	for _, r := range q.Tag {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._-", r)) {
			return q, errors.New("Tag 格式无效")
		}
	}
	return q, nil
}
func port(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if u.Scheme == "http" {
		return "80"
	}
	return "443"
}
func sameSearchHost(a, b *url.URL) bool {
	if registry.IsDockerHub(a.Scheme+"://"+a.Host) && registry.IsDockerHub(b.Scheme+"://"+b.Host) {
		return true
	}
	return strings.EqualFold(a.Hostname(), b.Hostname()) && port(a) == port(b)
}
func matchesSearchBase(q imageQuery, address string) bool {
	a, err := registry.Endpoint(q.Base)
	if err != nil {
		return false
	}
	b, err := registry.Endpoint(address)
	if err != nil {
		return false
	}
	if !q.ExplicitScheme {
		a.Scheme = b.Scheme
	}
	return a.Scheme == b.Scheme && sameSearchHost(a, b)
}

// Never synthesize an untrusted registry connection from search input.
func matchSearchMount(q imageQuery, current string, mounts []database.Registry) (database.Registry, bool, error) {
	if q.Base == "" {
		return database.Registry{}, false, nil
	}
	var found []database.Registry
	for _, r := range mounts {
		if matchesSearchBase(q, r.Address) {
			found = append(found, r)
		}
	}
	if len(found) == 1 {
		return found[0], true, nil
	}
	if len(found) > 1 {
		return database.Registry{}, false, errors.New("匹配到多个仓库，请在搜索中明确协议或仓库地址")
	}
	if matchesSearchBase(q, current) {
		return database.Registry{}, false, nil
	}
	return database.Registry{}, false, errors.New("未匹配到已挂载仓库，请先添加仓库")
}
func filterMatches(items []string, query string) []string {
	q := strings.ToLower(query)
	out := []string{}
	seen := map[string]bool{}
	for _, item := range items {
		if !seen[item] && strings.Contains(strings.ToLower(item), q) {
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}
func fuzzyMatches(items []string, query string) []string {
	q := strings.ToLower(query)
	out := []string{}
	seen := map[string]bool{}
	for _, item := range items {
		if !seen[item] && strings.Contains(strings.ToLower(item), q) {
			seen[item] = true
			out = append(out, item)
		}
	}
	rank := func(s string) int {
		if s == query {
			return 0
		}
		if strings.HasPrefix(strings.ToLower(s), q) {
			return 1
		}
		return 2
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := rank(out[i]), rank(out[j])
		if a != b {
			return a < b
		}
		return out[i] < out[j]
	})
	return out
}
func preferredTag(tags []string, query string) string {
	if query == "" {
		query = "latest"
	}
	for _, t := range tags {
		if t == query {
			return t
		}
	}
	if len(tags) == 1 {
		return tags[0]
	}
	return ""
}

func selectTags(tags []string, query string) ([]string, string) {
	matched := fuzzyMatches(tags, query)
	selected := preferredTag(matched, query)
	if selected != "" {
		matched = append([]string{selected}, removeString(matched, selected)...)
	}
	return matched, selected
}

type searchAPI interface {
	BrowseCatalog(context.Context, registry.CatalogOptions, registry.Credentials) ([]string, error)
	Tags(context.Context, string) ([]string, error)
}
type searchResult struct {
	Repos, Tags       []string
	Repo, Tag, Status string
}

func searchImages(ctx context.Context, api searchAPI, address string, opts registry.CatalogOptions, cred registry.Credentials, q imageQuery) (searchResult, error) {
	var out searchResult
	exact := registry.NormalizeRepository(address, q.Path)
	if registry.IsDockerHub(address) {
		opts.Provider = registry.ProviderHub
		opts.APIAddress = ""
		if opts.Namespace == "" {
			opts.Namespace = "library"
		}
		if ns, path, ok := strings.Cut(exact, "/"); ok {
			opts.Namespace = ns
			opts.NameFilter = path
		}
	}
	catalog, catalogErr := api.BrowseCatalog(ctx, opts, cred)
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	if catalogErr == nil {
		out.Repos = fuzzyMatches(catalog, q.Path)
	}
	if q.Path == "" {
		if catalogErr != nil {
			return out, catalogErr
		}
		out.Status = fmt.Sprintf("找到 %d 个镜像", len(out.Repos))
		return out, nil
	}
	// Exact paths are also useful for registries that hide their catalog,
	// or private images not included in the provider's public listing.
	var tags []string
	var tagErr error
	if !strings.HasSuffix(exact, "/") {
		tags, tagErr = api.Tags(ctx, exact)
		if tagErr == nil {
			if !containsString(out.Repos, exact) {
				out.Repos = append(out.Repos, exact)
			}
			out.Repo = exact
		}
	}
	if out.Repo == "" && len(out.Repos) == 1 {
		out.Repo = out.Repos[0]
		if out.Repo != exact || tagErr == nil {
			tags, tagErr = api.Tags(ctx, out.Repo)
		}
	}
	if len(out.Repos) == 0 {
		if tagErr != nil {
			return out, fmt.Errorf("未找到匹配镜像；直接查询失败: %w", tagErr)
		}
		if catalogErr != nil {
			return out, catalogErr
		}
		out.Status = "没有匹配的镜像"
		return out, nil
	}
	// Put exact selection first, preserving fuzzy ordering for the remainder.
	if out.Repo != "" {
		out.Repos = append([]string{out.Repo}, removeString(out.Repos, out.Repo)...)
	}
	out.Status = fmt.Sprintf("找到 %d 个镜像", len(out.Repos))
	if catalogErr != nil {
		out.Status += "；目录不可用，已直接查询镜像"
	}
	if out.Repo != "" {
		if tagErr != nil {
			return out, tagErr
		}
		out.Tags, out.Tag = selectTags(tags, q.Tag)
		out.Status += fmt.Sprintf(" · %d 个匹配 Tag", len(out.Tags))
	}
	return out, nil
}
func containsString(items []string, want string) bool {
	for _, s := range items {
		if s == want {
			return true
		}
	}
	return false
}
func removeString(items []string, want string) []string {
	out := []string{}
	for _, s := range items {
		if s != want {
			out = append(out, s)
		}
	}
	return out
}
