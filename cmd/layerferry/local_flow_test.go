package main

import (
	"context"
	"layerferry/internal/brand"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"layerferry/internal/store"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	testregistry "github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestLocalReferenceFields(t *testing.T) {
	for _, tc := range []struct{ ref, repo, tag string }{
		{"registry-1.docker.io/library/nginx:1.31", "library/nginx", "1.31"},
		{"nexus.example:5000/team/app:dev", "team/app", "dev"},
		{"nginx:latest", "library/nginx", "latest"},
		{"team/app", "team/app", "latest"},
	} {
		parts, err := splitLocalReference(tc.ref)
		if err != nil || parts.Repo != tc.repo || parts.Tag != tc.tag {
			t.Fatalf("%s: %+v %v", tc.ref, parts, err)
		}
		if _, err = parts.reference(); err != nil {
			t.Fatalf("%s: %v", tc.ref, err)
		}
	}
	parts := referenceParts{Base: "https://registry.example:5000", Repo: "project/image", Tag: "v2"}
	if ref, err := parts.reference(); err != nil || ref != "registry.example:5000/project/image:v2" {
		t.Fatalf("%s %v", ref, err)
	}
	for _, bad := range []referenceParts{{"https://user:pass@host", "repo", "tag"}, {"host.example", "repo:bad", "tag"}, {"host.example", "repo", ""}, {"host.example/path", "repo", "tag"}} {
		if _, err := bad.reference(); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestLocalImageManagementFlow(t *testing.T) {
	srv := httptest.NewServer(testregistry.New())
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	ref := host + "/team/image:v1"
	tag, err := name.NewTag(ref, name.Insecure)
	if err != nil {
		t.Fatal(err)
	}
	im, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = remote.Write(tag, im); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	db, err := database.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	images, err := store.OpenWithLimits(filepath.Join(dir, "images"), store.Limits{MaxStorageBytes: 64 << 20, MaxPullBytes: 32 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer images.Close()
	client, err := registry.NewClient(srv.URL, registry.Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	src, err := client.ImageSource("team/image")
	if err != nil {
		t.Fatal(err)
	}
	root, err := images.Pull(context.Background(), src, "v1", ref, "all", nil)
	if err != nil {
		t.Fatal(err)
	}
	var inv app.Invalidator
	m := &model{page: "本地镜像", store: db, images: images, invalidator: &inv}
	m.localItems, err = images.List()
	if err != nil {
		t.Fatal(err)
	}
	theme := darkAppearance()
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme})
	sess, err := headless.Open(ui.Configure(page, app.Config{Title: "Local flow", Width: 1280, Height: 850, Invalidator: &inv}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	defer func() { m.tasks.CancelAll(); m.tasks.Wait() }()
	frame := func() {
		t.Helper()
		if err := sess.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	click := func(label string) {
		t.Helper()
		if err := sess.ClickLabel(label); err != nil {
			t.Fatal(err)
		}
	}
	wait := func() {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for {
			frame()
			if !m.localBusy && m.tasks.ActiveCount() == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("task timeout")
			}
			time.Sleep(10 * time.Millisecond)
		}
		frame()
	}
	advance := func() {
		t.Helper()
		if err := sess.Advance(350 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	click(ref)
	wait()
	if m.localSelected != ref || !strings.Contains(m.localDetail, root.Digest.String()) {
		t.Fatal("detail not loaded")
	}
	click("添加Tag")
	advance()
	d := &m.localDialog
	if !d.open || d.parts.Base != host || d.parts.Repo != "team/image" || d.parts.Tag != "v1" {
		t.Fatalf("tag defaults %+v", d)
	}
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = bilingualScreenshot(sess, m, filepath.Join(out, "local-tag.png")); err != nil {
			t.Fatal(err)
		}
	}
	click("确认")
	wait()
	if !d.open || !strings.Contains(d.status, "Tag 重复") {
		t.Fatalf("duplicate not rejected: %+v", d)
	}
	d.parts.Tag = "v2"
	frame()
	click("确认")
	wait()
	advance()
	if d.open || len(m.localItems) != 2 {
		t.Fatalf("retag failed %s", m.localStatus)
	}
	alias := host + "/team/image:v2"
	for _, item := range m.localItems {
		if item.Digest != root.Digest {
			t.Fatal("retag changed digest")
		}
	}
	click("导入 / 导出 / 上传")
	click(alias)
	frame()
	if len(m.transfer.selected(m)) != 2 {
		t.Fatal("multi-select failed")
	}
	// The larger checkbox is drawn inside the existing row hit target.
	// Clicking its center must toggle exactly one reference, not twice.
	foundCheck := false
	for _, hit := range sess.Driver().Snapshot().Hits {
		if hit.Label != alias || hit.IsLabel || hit.Disabled {
			continue
		}
		b := hit.Bounds
		if err = sess.Driver().Click(b.X+22, b.Y+b.Height/2); err != nil {
			t.Fatal(err)
		}
		frame()
		foundCheck = true
		break
	}
	if !foundCheck || m.transfer.refs[alias] || len(m.transfer.selected(m)) != 1 {
		t.Fatal("checkbox click did not deselect exactly one image")
	}
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = os.MkdirAll(out, 0700); err != nil {
			t.Fatal(err)
		}
		if err = bilingualScreenshot(sess, m, filepath.Join(out, "transfer-checkbox.png")); err != nil {
			t.Fatal(err)
		}
	}
	click(alias)
	frame()
	if !m.transfer.refs[alias] || len(m.transfer.selected(m)) != 2 {
		t.Fatal("row click did not restore selection")
	}
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = os.MkdirAll(out, 0700); err != nil {
			t.Fatal(err)
		}
		if err = bilingualScreenshot(sess, m, filepath.Join(out, "transfer.png")); err != nil {
			t.Fatal(err)
		}
	}
	click("导出镜像")
	advance()
	if !m.transfer.modalOpen || m.transfer.modalKind != "export" {
		t.Fatal("export modal missing")
	}
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = bilingualScreenshot(sess, m, filepath.Join(out, "export.png")); err != nil {
			t.Fatal(err)
		}
	}
	outDir := t.TempDir()
	dirCalls := 0
	m.dialogs.directory = func(app.OpenDirectoryOptions) (string, error) {
		dirCalls++
		if dirCalls == 1 {
			return "", app.ErrCanceled
		}
		return outDir, nil
	}
	click("选择目录")
	frame()
	if !m.transfer.modalOpen || m.transfer.outputDir != "" {
		t.Fatal("cancel directory picker failed")
	}
	click("选择目录")
	frame()
	if !m.transfer.modalOpen || m.transfer.outputDir != outDir {
		t.Fatal("directory picker failed")
	}
	m.transfer.format = store.OCIArchive
	m.transfer.extension = ".tar.gz"
	frame()
	click("确认导出")
	wait()
	advance()
	if m.transfer.modalOpen || !strings.Contains(m.transfer.status, "已完成 2/2 项导出") {
		t.Fatalf("export failed: %s", m.transfer.status)
	}
	archives := []string{filepath.Join(outDir, "team_image_v1.tar.gz"), filepath.Join(outDir, "team_image_v2.tar.gz")}
	for _, path := range archives {
		if _, err = os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	// Destination is an isolated registry; preserve source repository and tag.
	dst := httptest.NewServer(testregistry.New())
	defer dst.Close()
	if err = db.AddConfig(database.Registry{Name: "Destination registry", Address: dst.URL, Provider: registry.ProviderV2}); err != nil {
		t.Fatal(err)
	}
	m.refresh()
	frame()
	click("上传镜像")
	advance()
	if !m.transfer.modalOpen || m.transfer.modalKind != "push" {
		t.Fatal("push modal missing")
	}
	m.transfer.target = m.registries[0]
	frame()
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = bilingualScreenshot(sess, m, filepath.Join(out, "upload.png")); err != nil {
			t.Fatal(err)
		}
	}
	// Both credentials must be visible above the fixed footer without scrolling.
	visibleCredentials := 0
	for _, hit := range sess.Driver().Snapshot().Hits {
		if !hit.IsLabel && (hit.Label == "临时用户名" || hit.Label == "临时密码 / Token") {
			if hit.Bounds.Height < 37 {
				t.Fatal("credential field clipped")
			}
			visibleCredentials++
		}
	}
	if visibleCredentials != 2 {
		t.Fatalf("visible credentials: %d", visibleCredentials)
	}
	for _, hit := range sess.Driver().Snapshot().Hits {
		if hit.Layer > 0 && (hit.Label == "目标镜像名称" || hit.Label == "目标 Tag" || hit.Label == ref || hit.Label == alias) {
			t.Fatal("obsolete upload input")
		}
	}
	click("确认上传")
	wait()
	advance()
	if m.transfer.modalOpen || !strings.Contains(m.transfer.status, "已完成 2/2 项上传") {
		t.Fatalf("upload failed: %s", m.transfer.status)
	}
	dest, err := registry.NewClient(dst.URL, registry.Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"v1", "v2"} {
		got, exists, err := dest.Inspect(context.Background(), "team/image", tag)
		if err != nil || !exists || got != root.Digest.String() {
			t.Fatalf("upload %s: %s %v", tag, got, err)
		}
	}
	if len(m.transfer.selected(m)) != 2 {
		t.Fatal("selection changed after upload")
	}
	// Re-import is triggered directly by the native picker, no confirmation.
	m.dialogs.open = func(app.OpenFileOptions) ([]string, error) { return archives, nil }
	click("导入镜像")
	wait()
	if m.transfer.modalOpen || !strings.Contains(m.transfer.status, "已完成 2/2 项导入") {
		t.Fatalf("import failed: %s", m.transfer.status)
	}
	click("本地镜像")
	frame()
	// The second row's delete control must not delete the selected first row.
	var deletes []struct{ x, y float32 }
	for _, hit := range sess.Driver().Snapshot().Hits {
		if hit.Label == "删除引用" && !hit.IsLabel && !hit.Disabled {
			b := hit.Bounds
			deletes = append(deletes, struct{ x, y float32 }{b.X + b.Width/2, b.Y + b.Height/2})
		}
	}
	if len(deletes) != 2 {
		t.Fatalf("expected two delete buttons, got %d", len(deletes))
	}
	if err = sess.Driver().Click(deletes[1].x, deletes[1].y); err != nil {
		t.Fatal(err)
	}
	wait()
	if len(m.localItems) != 1 || store.Ref(m.localItems[0]) != ref || m.localSelected != ref {
		t.Fatal("deleted wrong reference")
	}
	click("垃圾回收")
	wait()
	advance()
	if !d.open || !d.ready || !strings.Contains(d.status, "预计可回收0个Blob、0个残留临时文件") {
		t.Fatalf("bad GC preview: %+v", d)
	}
	if out := brand.Env("PREVIEW_DIR"); out != "" {
		if err = os.MkdirAll(out, 0700); err != nil {
			t.Fatal(err)
		}
		if err = bilingualScreenshot(sess, m, filepath.Join(out, "local-gc.png")); err != nil {
			t.Fatal(err)
		}
	}
	var warningText strings.Builder
	for _, label := range sess.Driver().Snapshot().Labels {
		if label.Layer > 0 {
			warningText.WriteString(label.Value)
		}
	}
	normalize := func(s string) string { return strings.Join(strings.Fields(s), "") }
	if !strings.Contains(normalize(warningText.String()), normalize("确认执行垃圾回收？仅清理无引用 Blob 和残留临时文件，不影响远程仓库。执行时重新检查引用。")) {
		t.Fatalf("confirmation warning not visible: %s", warningText.String())
	}
	click("取消")
	advance()
	if d.open {
		t.Fatal("GC cancel did not close")
	}
	click("删除引用")
	wait()
	if len(m.localItems) != 0 || m.localSelected != "" || m.localDetail != "" {
		t.Fatal("selected reference not removed")
	}
	click("垃圾回收")
	wait()
	advance()
	if !d.open || !d.ready || strings.Contains(d.status, "预计可回收0个Blob") {
		t.Fatalf("expected unreferenced blobs: %+v", d)
	}
	click("确认执行")
	wait()
	advance()
	if d.open || !strings.Contains(m.localStatus, "已回收") {
		t.Fatalf("GC not completed: %s", m.localStatus)
	}
}
