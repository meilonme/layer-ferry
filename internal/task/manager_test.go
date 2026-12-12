package task

import (
	"context"
	"errors"
	"testing"
)

func TestLifecycle(t *testing.T) {
	var m Manager
	id, ctx := m.Begin(context.Background(), "pull", "demo", true)
	m.Progress(id, 100, 200, 5)
	if !m.Cancel(id) || !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("cancel not delivered")
	}
	if m.Snapshot()[0].State != Cancelling {
		t.Fatal("expected cancelling")
	}
	m.Finish(id, ctx.Err(), "cancelled")
	r := m.Snapshot()[0]
	if r.State != Cancelled || r.Downloaded != 100 || r.Reused != 200 || r.Cancellable || r.Ended.IsZero() {
		t.Fatalf("%+v", r)
	}
	if m.Cancel(id) {
		t.Fatal("finished task cancellable")
	}
	id, _ = m.Begin(context.Background(), "remove", "demo", false)
	if m.Cancel(id) {
		t.Fatal("atomic operation cancellable")
	}
	m.Finish(id, nil, "ok")
	if m.Snapshot()[1].State != Completed {
		t.Fatal("expected completed")
	}
}
func TestBoundedHistory(t *testing.T) {
	var m Manager
	active, _ := m.Begin(context.Background(), "pull", "active", true)
	for i := 0; i < 120; i++ {
		id, _ := m.Begin(context.Background(), "gc", "test", false)
		m.Finish(id, nil, "ok")
	}
	rs := m.Snapshot()
	if len(rs) != 100 || rs[0].ID != active {
		t.Fatal("history pruning removed active task")
	}
}
