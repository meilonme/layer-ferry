package main

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/database"
)

func TestNativeDialogRejectsReentry(t *testing.T) {
	var d nativeDialogs
	var pending []func()
	schedule := func(fn func()) { pending = append(pending, fn) }
	calls := 0
	d.after(schedule, func() {
		calls++
		d.after(schedule, func() { t.Fatal("nested dialog opened") })
	})
	d.after(schedule, func() { t.Fatal("duplicate dialog scheduled") })
	if !d.pending || calls != 0 || len(pending) != 1 {
		t.Fatal("dialog did not wait until event completed")
	}
	pending[0]()
	if d.pending || calls != 1 || len(pending) != 1 {
		t.Fatal("dialog gate not released")
	}
	d.after(schedule, func() { calls++ })
	pending[1]()
	if calls != 2 || d.pending {
		t.Fatal("new explicit request not accepted")
	}
}

func TestNativeDialogCancellationFlow(t *testing.T) {
	db, err := database.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var inv app.Invalidator
	m := &model{page: "镜像传输", store: db, invalidator: &inv}
	m.transfer.status = "original status"
	calls := 0
	m.dialogs.open = func(opts app.OpenFileOptions) ([]string, error) {
		calls++
		if !m.dialogs.pending {
			t.Fatal("dialog guard inactive")
		}
		if !opts.AllowMultiple {
			t.Fatal("import multi-select disabled")
		}
		switch calls {
		case 1:
			return nil, app.ErrCanceled
		case 2:
			return nil, nil
		default:
			return nil, errors.New("synthetic failure")
		}
	}
	page := ui.NewPage(ui.PageConfig{View: m.view})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 1280, Height: 850, Invalidator: &inv}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	click := func(label string) {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if hit.Label == label && !hit.IsLabel && !hit.Disabled {
				b := hit.Bounds
				if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("control %q missing", label)
	}
	repaint := func() {
		t.Helper()
		for i := 0; i < 5; i++ {
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := 1; i <= 3; i++ {
		click("导入镜像")
		repaint()
		if calls != i || m.dialogs.pending || m.transfer.modalOpen || m.tasks.ActiveCount() != 0 {
			t.Fatalf("unexpected import action %d", calls)
		}
		if i <= 2 && m.transfer.status != "original status" {
			t.Fatal("cancel reported as error")
		}
	}
	if m.transfer.status != "synthetic failure" {
		t.Fatal("picker failure not reported")
	}
	click("设置")
	m.imageDirInput = "original"
	dirCalls := 0
	m.dialogs.directory = func(app.OpenDirectoryOptions) (string, error) {
		dirCalls++
		if dirCalls == 1 {
			return "", app.ErrCanceled
		}
		return "new", nil
	}
	click("选择目录")
	repaint()
	if dirCalls != 1 || m.imageDirInput != "original" {
		t.Fatal("directory cancellation failed")
	}
	click("选择目录")
	repaint()
	if dirCalls != 2 || m.imageDirInput != "new" {
		t.Fatal("directory selection failed")
	}
}
