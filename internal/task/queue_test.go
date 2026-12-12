package task

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestQueueLanesAndCancel(t *testing.T) {
	var m Manager
	a, ac, ar, err := m.Enqueue(context.Background(), "pull", "a", LaneCAS)
	if err != nil {
		t.Fatal(err)
	}
	b, bc, br, err := m.Enqueue(context.Background(), "pull", "b", LaneCAS)
	if err != nil {
		t.Fatal(err)
	}
	c, cc, cr, err := m.Enqueue(context.Background(), "sync", "c", LaneRemote)
	if err != nil {
		t.Fatal(err)
	}
	if err = WaitTurn(ac, ar); err != nil {
		t.Fatal(err)
	}
	if err = WaitTurn(cc, cr); err != nil {
		t.Fatal(err)
	}
	select {
	case <-br:
		t.Fatal("same lane started concurrently")
	default:
	}
	if !m.Cancel(b) {
		t.Fatal("queued cancellation rejected")
	}
	if err = WaitTurn(bc, br); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	m.Finish(b, err, "cancelled")
	d, dc, dr, err := m.Enqueue(context.Background(), "pull", "d", LaneCAS)
	if err != nil {
		t.Fatal(err)
	}
	m.Finish(a, nil, "ok")
	select {
	case <-dr:
	case <-time.After(time.Second):
		t.Fatal("next task did not start")
	}
	if err = WaitTurn(dc, dr); err != nil {
		t.Fatal(err)
	}
	m.Finish(d, nil, "ok")
	m.Finish(c, nil, "ok")
	m.Wait()
	if m.ActiveCount() != 0 {
		t.Fatal("active task leak")
	}
}
func TestQueueBoundAndConcurrency(t *testing.T) {
	var m Manager
	ids := []uint64{}
	ctxs := []context.Context{}
	ready := []<-chan struct{}{}
	for i := 0; i < MaxConcurrent+MaxQueued; i++ {
		id, ctx, r, err := m.Enqueue(context.Background(), "job", "", "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
		ctxs = append(ctxs, ctx)
		ready = append(ready, r)
	}
	for i, ch := range ready {
		select {
		case <-ch:
			if i >= MaxConcurrent {
				t.Fatal("worker limit exceeded")
			}
		default:
			if i < MaxConcurrent {
				t.Fatal("worker did not start")
			}
		}
	}
	if _, _, _, err := m.Enqueue(context.Background(), "extra", "", ""); err == nil {
		t.Fatal("queue limit not enforced")
	}
	m.CancelAll()
	for i, id := range ids {
		m.Finish(id, WaitTurn(ctxs[i], ready[i]), "cancel")
	}
	m.Wait()
}
func TestQueueShutdown(t *testing.T) {
	var m Manager
	ids := []uint64{}
	ctxs := []context.Context{}
	ready := []<-chan struct{}{}
	for i := 0; i < 4; i++ {
		id, ctx, r, err := m.Enqueue(context.Background(), "pull", "", LaneCAS)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
		ctxs = append(ctxs, ctx)
		ready = append(ready, r)
	}
	m.CancelAll()
	for i, id := range ids {
		err := WaitTurn(ctxs[i], ready[i])
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		m.Finish(id, err, "cancelled")
	}
	m.Wait()
	if _, _, _, err := m.Enqueue(context.Background(), "pull", "", LaneCAS); err == nil {
		t.Fatal("queue accepted work after shutdown")
	}
}
