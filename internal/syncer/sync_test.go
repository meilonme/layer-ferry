package syncer_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	testregistry "github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"layerferry/internal/registry"
	"layerferry/internal/store"
	"layerferry/internal/syncer"
)

func tag(t *testing.T, url, ref string) name.Tag {
	t.Helper()
	n, err := name.NewTag(strings.TrimPrefix(url, "http://")+"/"+ref, name.Insecure)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
func image(t *testing.T, arch string) v1.Image {
	t.Helper()
	im, err := random.Image(2048, 1)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := im.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	cfg = cfg.DeepCopy()
	cfg.OS = "linux"
	cfg.Architecture = arch
	im, err = mutate.ConfigFile(im, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return im
}
func TestSyncPlanAndExecute(t *testing.T) {
	ctx := context.Background()
	a := httptest.NewServer(testregistry.New())
	defer a.Close()
	b := httptest.NewServer(testregistry.New())
	defer b.Close()
	amd, arm, other := image(t, "amd64"), image(t, "arm64"), image(t, "amd64")
	idx := mutate.AppendManifests(empty.Index, mutate.IndexAddendum{Add: amd, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "amd64"}}}, mutate.IndexAddendum{Add: arm, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm64"}}})
	if err := remote.WriteIndex(tag(t, a.URL, "src/demo:v1"), idx); err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(tag(t, a.URL, "src/demo:v2"), amd); err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(tag(t, b.URL, "mirror/demo:v2"), other); err != nil {
		t.Fatal(err)
	}
	src, err := registry.NewClient(a.URL, registry.Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	dst, err := registry.NewClient(b.URL, registry.Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := syncer.Config{SourceAddress: a.URL, TargetAddress: b.URL, Selection: "src/demo:*", SourcePrefix: "src", TargetPrefix: "mirror", Policy: syncer.Report, Mode: syncer.Direct}
	build := func() syncer.Plan {
		t.Helper()
		p, err := syncer.Build(ctx, cfg, src, dst, registry.CatalogOptions{}, registry.Credentials{})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	cfg.Selection = "src/*"
	wildcard := build()
	if len(wildcard.Entries) != 2 {
		t.Fatalf("namespace wildcard %+v", wildcard)
	}
	cfg.Selection = "*"
	all := build()
	if len(all.Entries) != 2 {
		t.Fatalf("full catalog wildcard %+v", all)
	}
	if err := remote.Write(tag(t, a.URL, "other/team/image:v3"), amd); err != nil {
		t.Fatal(err)
	}
	cfg.Selection = "src/demo:v2\nother/team/image:v3"
	cfg.SourcePrefix, cfg.TargetPrefix = "", ""
	cfg.PrefixMappings = []syncer.PrefixMapping{{Source: "src", Target: "mirror-a"}, {Source: "other", Target: "unused"}, {Source: "other/team", Target: "mirror-b"}}
	multi := build()
	if len(multi.Entries) != 2 {
		t.Fatalf("multi-prefix plan: %+v", multi)
	}
	for i, want := range []string{"mirror-a/demo", "mirror-b/image"} {
		if multi.Entries[i].TargetRepo != want {
			t.Fatalf("entry %d: %+v", i, multi.Entries[i])
		}
	}
	for _, e := range multi.Entries {
		if _, exists, err := dst.Inspect(ctx, e.TargetRepo, e.TargetTag); err != nil || exists {
			t.Fatalf("preview wrote %s: %v", e.TargetRepo, err)
		}
	}
	resultsMulti, err := syncer.Execute(ctx, multi, src, dst, nil, nil, nil)
	if err != nil || len(resultsMulti) != 2 {
		t.Fatalf("multi-prefix execute: %+v %v", resultsMulti, err)
	}
	for _, e := range multi.Entries {
		if got, exists, err := dst.Inspect(ctx, e.TargetRepo, e.TargetTag); err != nil || !exists || got != e.Digest {
			t.Fatalf("target %s: %s %v", e.TargetRepo, got, err)
		}
	}
	cfg.Selection = "src/demo:v2 => explicit/demo:custom"
	explicit := build()
	if len(explicit.Entries) != 1 || explicit.Entries[0].TargetRepo != "explicit/demo" {
		t.Fatal("explicit mapping was changed")
	}
	cfg.PrefixMappings = nil
	cfg.SourcePrefix, cfg.TargetPrefix = "src", "mirror"
	cfg.Selection = "src/demo:*"
	plan := build()
	if len(plan.Entries) != 2 || plan.Entries[0].Action != "copy" || plan.Entries[1].Action != "conflict" {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	if _, exists, err := dst.Inspect(ctx, "mirror/demo", "v1"); err != nil || exists {
		t.Fatalf("preview wrote destination: %v %v", exists, err)
	}
	// Change source tag after preview. Copy must still use the old pinned index.
	if err := remote.Write(tag(t, a.URL, "src/demo:v1"), other); err != nil {
		t.Fatal(err)
	}
	results, err := syncer.Execute(ctx, plan, src, dst, nil, func(int, int, syncer.Entry, int64, int64) {}, nil)
	if err == nil || len(results) != 2 || results[0].Status != "copied" || results[1].Status != "conflict" {
		t.Fatalf("report result: %+v %v", results, err)
	}
	digest, _ := idx.Digest()
	got, exists, err := dst.Inspect(ctx, "mirror/demo", "v1")
	if err != nil || !exists || got != digest.String() {
		t.Fatalf("pinned index: %s %v", got, err)
	}
	cfg.Selection = "src/demo:v2"
	cfg.Policy = syncer.Skip
	plan = build()
	if plan.Entries[0].Action != "skip" {
		t.Fatal("skip plan incorrect")
	}
	results, err = syncer.Execute(ctx, plan, src, dst, nil, nil, nil)
	if err != nil || results[0].Status != "skip" {
		t.Fatalf("skip %+v %v", results, err)
	}
	cfg.Policy = syncer.Overwrite
	plan = build()
	if err = remote.Write(tag(t, b.URL, "mirror/demo:v2"), arm); err != nil {
		t.Fatal(err)
	}
	results, err = syncer.Execute(ctx, plan, src, dst, nil, nil, nil)
	if err == nil || results[0].Status != "failed" {
		t.Fatalf("changed target accepted: %+v %v", results, err)
	}
	plan = build()
	results, err = syncer.Execute(ctx, plan, src, dst, nil, nil, nil)
	if err != nil || results[0].Status != "copied" {
		t.Fatalf("overwrite %+v %v", results, err)
	}
	plan = build()
	if plan.Entries[0].Action != "same" {
		t.Fatal("incremental sync did not skip identical digest")
	}
	results, err = syncer.Execute(ctx, plan, src, dst, nil, nil, nil)
	if err != nil || results[0].Status != "same" {
		t.Fatalf("same %+v %v", results, err)
	}
	cfg.Selection = "src/demo:v2 => custom/path:new"
	cfg.Mode = syncer.Local
	cfg.Policy = syncer.Report
	local, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	plan = build()
	results, err = syncer.Execute(ctx, plan, src, dst, local, nil, nil)
	if err != nil || results[0].Status != "copied" {
		t.Fatalf("local %+v %v", results, err)
	}
	refs, err := local.List()
	if err != nil || len(refs) != 1 {
		t.Fatalf("cache %+v %v", refs, err)
	}
	expected, _ := amd.Digest()
	got, exists, err = dst.Inspect(ctx, "custom/path", "new")
	if err != nil || !exists || got != expected.String() {
		t.Fatalf("local destination: %s %v", got, err)
	}
	cfg.Selection = "src/demo:v2 => custom/path:new\nsrc/demo:v1 => custom/path:new"
	if _, err = syncer.Build(ctx, cfg, src, dst, registry.CatalogOptions{}, registry.Credentials{}); err == nil {
		t.Fatal("duplicate mapping accepted")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = syncer.Execute(cancelled, plan, src, dst, local, nil, nil); err == nil {
		t.Fatal("cancelled sync accepted")
	}
}
