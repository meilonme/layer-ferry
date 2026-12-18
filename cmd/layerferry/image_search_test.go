package main

import (
	"context"
	"errors"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestDockerHubPublicSearch(t *testing.T) {
	if os.Getenv("DOCKER_UI_TEST_HUB") != "1" {
		t.Skip("opt-in public registry read-only test")
	}
	const address = "https://registry-1.docker.io"
	c, err := registry.NewClient(address, registry.Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	r, err := searchImages(ctx, c, address, registry.CatalogOptions{}, registry.Credentials{}, imageQuery{Path: "nginx", Tag: "latest"})
	if err != nil || r.Repo != "library/nginx" || r.Tag != "latest" {
		t.Fatalf("public search: %s %s %v", r.Repo, r.Tag, err)
	}
	info, err := c.Manifest(ctx, r.Repo, r.Tag)
	if err != nil || info.Digest == "" {
		t.Fatalf("manifest read: %v", err)
	}
	t.Logf("Docker Hub anonymous search succeeded: %s:%s; %s", r.Repo, r.Tag, r.Status)
	ctx2, cancel2 := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel2()
	repos, err := c.BrowseCatalog(ctx2, registry.CatalogOptions{Provider: registry.ProviderHub, Namespace: "library", NameFilter: "ngin"}, registry.Credentials{})
	if err != nil {
		t.Fatalf("public fuzzy catalog: %v", err)
	}
	if !containsString(repos, "library/nginx") {
		t.Fatalf("missing nginx: %v", repos)
	}
	t.Logf("Docker Hub public fuzzy catalog: %d result(s)", len(repos))
}
func TestParseImageQuery(t *testing.T) {
	mounts := []database.Registry{{Address: "https://nexus:5000"}, {Address: "http://harbor"}}
	for _, tc := range []struct {
		input string
		want  imageQuery
	}{
		{"nginx", imageQuery{Path: "nginx"}},
		{"library/nginx:1.31", imageQuery{Path: "library/nginx", Tag: "1.31"}},
		{"registry-1.docker.io/library/nginx:1.31", imageQuery{Base: "registry-1.docker.io", Path: "library/nginx", Tag: "1.31"}},
		{"https://registry-1.docker.io/nginx:latest", imageQuery{Base: "https://registry-1.docker.io", Path: "nginx", Tag: "latest", ExplicitScheme: true}},
		{"10.0.0.1:5000/team/app:V2", imageQuery{Base: "10.0.0.1:5000", Path: "team/app", Tag: "V2"}},
		{"harbor/team/app", imageQuery{Base: "harbor", Path: "team/app"}},
		{"[::1]:5000/team/app:dev", imageQuery{Base: "[::1]:5000", Path: "team/app", Tag: "dev"}},
		{"project/", imageQuery{Path: "project/"}},
		{"", imageQuery{}},
	} {
		got, err := parseImageQuery(tc.input, mounts)
		if err != nil || got != tc.want {
			t.Errorf("%q: %+v %v", tc.input, got, err)
		}
	}
	for _, bad := range []string{"https://user:pass@host/repo", "https://host/repo?x=y", "ftp://host/repo", "host.example/../repo", "nginx:", "repo@sha256:abcd", "repo:bad/tag", "//repo", "registry.example/"} {
		if _, err := parseImageQuery(bad, mounts); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
func TestMatchSearchMount(t *testing.T) {
	mounts := []database.Registry{{ID: 1, Address: "https://registry-1.docker.io"}, {ID: 2, Address: "http://nexus.local:5000"}, {ID: 3, Address: "https://nexus.local:5000"}}
	for _, tc := range []struct {
		base     string
		explicit bool
		id       int64
		fail     bool
	}{
		{"docker.io", false, 1, false}, {"registry-1.docker.io:443", false, 1, false}, {"http://nexus.local:5000", true, 2, false}, {"https://nexus.local:5000", true, 3, false}, {"nexus.local:5000", false, 0, true}, {"unknown.local", false, 0, true},
	} {
		r, ok, err := matchSearchMount(imageQuery{Base: tc.base, ExplicitScheme: tc.explicit}, "https://registry-1.docker.io", mounts)
		if (err != nil) != tc.fail || r.ID != tc.id || ok != (!tc.fail) {
			t.Errorf("%s: %+v %v %v", tc.base, r, ok, err)
		}
	}
	b := browser{address: "https://old.example", username: "old"}
	b.password.SetText("old-secret")
	b = newMountedBrowser(mounts[1])
	if b.username != "" || b.password.Text() != "" || b.address != mounts[1].Address {
		t.Fatal("credentials leaked on switch")
	}
}

func TestFilterMatchesPreservesServerOrder(t *testing.T) {
	got := filterMatches([]string{"team/z", "team/a", "team/z"}, "team/")
	if !reflect.DeepEqual(got, []string{"team/z", "team/a"}) {
		t.Fatalf("unexpected order: %v", got)
	}
}

type fakeSearch struct {
	catalog    []string
	tags       map[string][]string
	catalogErr error
	seen       []string
	options    registry.CatalogOptions
}

func (f *fakeSearch) BrowseCatalog(_ context.Context, o registry.CatalogOptions, _ registry.Credentials) ([]string, error) {
	f.options = o
	return f.catalog, f.catalogErr
}
func (f *fakeSearch) Tags(_ context.Context, r string) ([]string, error) {
	f.seen = append(f.seen, r)
	if tags, ok := f.tags[r]; ok {
		return tags, nil
	}
	return nil, errors.New("not found")
}
func TestSearchFuzzyAndExact(t *testing.T) {
	f := &fakeSearch{catalog: []string{"library/nginx", "library/nginx-exporter", "library/redis"}, tags: map[string][]string{"library/nginx": {"1.31-alpine", "1.31", "latest", "1.30"}}}
	got, err := searchImages(context.Background(), f, "https://registry-1.docker.io", registry.CatalogOptions{}, registry.Credentials{}, imageQuery{Path: "nginx", Tag: "1.31"})
	if err != nil || got.Repo != "library/nginx" || got.Tag != "1.31" || !reflect.DeepEqual(got.Repos, []string{"library/nginx", "library/nginx-exporter"}) || !reflect.DeepEqual(got.Tags, []string{"1.31", "1.31-alpine"}) {
		t.Fatalf("%+v %v", got, err)
	}
	if f.options.Provider != registry.ProviderHub || f.options.Namespace != "library" || !reflect.DeepEqual(f.seen, []string{"library/nginx"}) {
		t.Fatalf("%+v %v", f.options, f.seen)
	}
	got, err = searchImages(context.Background(), f, "https://registry-1.docker.io", registry.CatalogOptions{}, registry.Credentials{}, imageQuery{Path: "nginx", Tag: "1.3"})
	if err != nil || got.Tag != "" || len(got.Tags) != 3 {
		t.Fatalf("ambiguous tag %+v %v", got, err)
	}
	got, err = searchImages(context.Background(), f, "https://registry-1.docker.io", registry.CatalogOptions{}, registry.Credentials{}, imageQuery{Path: "nginx"})
	if err != nil || got.Tag != "latest" || got.Tags[0] != "latest" {
		t.Fatalf("default latest %+v %v", got, err)
	}
}
func TestSearchCatalogFallback(t *testing.T) {
	f := &fakeSearch{catalogErr: errors.New("disabled"), tags: map[string][]string{"team/private": {"dev-01"}}}
	got, err := searchImages(context.Background(), f, "https://registry.example", registry.CatalogOptions{}, registry.Credentials{}, imageQuery{Path: "team/private", Tag: "dev"})
	if err != nil || got.Repo != "team/private" || got.Tag != "dev-01" {
		t.Fatalf("%+v %v", got, err)
	}
	f = &fakeSearch{catalog: []string{"team/myapp", "team/myapp2"}, tags: map[string][]string{}}
	got, err = searchImages(context.Background(), f, "https://registry.example", registry.CatalogOptions{}, registry.Credentials{}, imageQuery{Path: "myapp"})
	if err != nil || got.Repo != "" || len(got.Repos) != 2 {
		t.Fatalf("ambiguous repo %+v %v", got, err)
	}
}
