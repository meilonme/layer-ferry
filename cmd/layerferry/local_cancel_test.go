package main

import (
	"context"
	"errors"
	"testing"

	"layerferry/internal/task"
)

func TestCancelTransferSelection(t *testing.T) {
	var m model
	type job struct {
		id    uint64
		ctx   context.Context
		ready <-chan struct{}
		kind  string
	}
	var jobs []job
	for _, kind := range []string{"pull", "export", "push", "sync-plan", "gc"} {
		id, ctx, ready, err := m.tasks.Enqueue(context.Background(), kind, "", task.LaneCAS)
		if err != nil {
			t.Fatal(err)
		}
		jobs = append(jobs, job{id, ctx, ready, kind})
	}
	ids := m.activeTransferIDs()
	if len(ids) != 3 {
		t.Fatalf("unexpected transfer count %d", len(ids))
	}
	for _, id := range ids {
		if !m.tasks.Cancel(id) {
			t.Fatal("cancel failed")
		}
	}
	for _, j := range jobs {
		wantCancel := j.kind == "pull" || j.kind == "export" || j.kind == "push"
		if errors.Is(j.ctx.Err(), context.Canceled) != wantCancel {
			t.Fatalf("wrong cancellation for %s", j.kind)
		}
	}
	m.tasks.CancelAll()
	for _, j := range jobs {
		m.tasks.Finish(j.id, task.WaitTurn(j.ctx, j.ready), "cancelled")
	}
	m.tasks.Wait()
	if len(m.activeTransferIDs()) != 0 {
		t.Fatal("finished task reported active")
	}
}
