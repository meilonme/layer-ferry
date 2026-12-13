package main

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/brand"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRegistryModalHelp(t *testing.T) {
	db, err := database.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var inv app.Invalidator
	theme := darkAppearance()
	m := &model{page: "远程仓库", store: db, invalidator: &inv, language: languageChinese}
	m.openRegistry(database.Registry{})
	page := ui.NewPage(ui.PageConfig{View: m.view, Theme: &theme})
	sess, err := headless.Open(ui.Configure(page, app.Config{Width: 1280, Height: 850, Invalidator: &inv}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	frame := func() {
		t.Helper()
		if err := sess.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	advance := func() {
		t.Helper()
		if err := sess.Advance(700 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	hover := func(want string) {
		t.Helper()
		if err := sess.Move(100, 90); err != nil {
			t.Fatal(err)
		}
		advance()
		found := false
		for _, h := range sess.Driver().Snapshot().Hits {
			if h.Label == want && !h.IsLabel {
				b := h.Bounds
				if err := sess.Move(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
					t.Fatal(err)
				}
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("help icon missing: %q", want)
		}
		advance()
		var parts []string
		for _, l := range sess.Driver().Snapshot().Labels {
			if l.Layer == ui.TooltipLayer {
				parts = append(parts, l.Value)
			} else if strings.Contains(l.Value, want) {
				t.Fatalf("inline help still visible: %q", l.Value)
			}
		}
		normalize := func(v string) string { return strings.Join(strings.Fields(v), "") }
		if !strings.Contains(normalize(strings.Join(parts, "")), normalize(want)) {
			t.Fatalf("tooltip missing: %q; got %q", want, parts)
		}
	}
	shot := func(name string) {
		t.Helper()
		if dir := brand.Env("PREVIEW_DIR"); dir != "" {
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := sess.Screenshot(filepath.Join(dir, name+".png")); err != nil {
				t.Fatal(err)
			}
		}
	}
	advance()
	if err = sess.Expect("text", "身份认证与测试链接"); err != nil {
		t.Fatal(err)
	}
	var repoY float32
	for _, h := range sess.Driver().Snapshot().Hits {
		if h.Label == "测试镜像名称" && !h.IsLabel {
			repoY = h.Bounds.Y
		}
	}
	if repoY == 0 {
		t.Fatal("test repository not visible in authentication section")
	}
	for _, l := range sess.Driver().Snapshot().Labels {
		if l.Value == "测试链接" {
			t.Fatal("separate test section still present")
		}
		if l.Value == "高级设置" && l.Bounds.Y < repoY {
			t.Fatal("advanced section precedes test repository")
		}
	}
	// Test action is anchored left; cancel and save stay right.
	var testX, cancelX, saveX float32
	for _, h := range sess.Driver().Snapshot().Hits {
		if h.IsLabel {
			continue
		}
		switch h.Label {
		case "测试连接及鉴权":
			testX = h.Bounds.X
		case "取消":
			cancelX = h.Bounds.X
		case "保存仓库":
			saveX = h.Bounds.X
		case "展开高级设置", "收起高级设置":
			t.Fatal("obsolete advanced toggle")
		}
	}
	if testX == 0 || cancelX-testX < 150 || saveX <= cancelX {
		t.Fatalf("footer placement: %v %v %v", testX, cancelX, saveX)
	}
	hover("保存匿名配置时将删除该地址原有的凭据。")
	shot("registry-anonymous-tooltip-zh")
	m.language = languageEnglish
	frame()
	hover("Saving anonymous access removes existing credentials for this address.")
	shot("registry-anonymous-tooltip-en")
	m.editor.auth = authKeep
	m.editor.saved = true
	frame()
	hover("Use existing credentials in Windows Credential Manager.")
	m.editor.auth = authToken
	m.editor.config.Provider = registry.ProviderHarbor
	m.editor.user = "demo"
	m.editor.password.SetText("synthetic")
	frame()
	hover("Credentials are stored in Windows Credential Manager, not SQLite.")
	frame()
	if err = sess.Move(640, 450); err != nil {
		t.Fatal(err)
	}
	if err = sess.Scroll(gfx.ScrollEvent{X: 640, Y: 450, DeltaY: 900, Precise: true}); err != nil {
		t.Fatal(err)
	}
	advance()
	frame()
	hover("Separate HTTPS origins with commas. Only enter trusted authentication services. Registry credentials may be sent to these origins.")
	shot("registry-advanced-tooltip-en")
	if err = sess.Move(100, 90); err != nil {
		t.Fatal(err)
	}
	advance()
	if err = sess.Scroll(gfx.ScrollEvent{X: 640, Y: 450, DeltaY: 900, Precise: true}); err != nil {
		t.Fatal(err)
	}
	advance()
	if err = sess.Scroll(gfx.ScrollEvent{X: 640, Y: 450, DeltaY: -900, Precise: true}); err != nil {
		t.Fatal(err)
	}
	advance()
	if err = sess.Expect("text", "Authentication and connection test"); err != nil {
		t.Fatal(err)
	}
	shot("registry-test-section-en")
	if err = sess.ClickLabel("Save registry"); err != nil {
		t.Fatal(err)
	}
	frame()
	if m.editor.status != "请输入仓库名称" || !m.editor.open {
		t.Fatalf("validation changed: %q", m.editor.status)
	}
}
