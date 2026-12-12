package task

import (
	"context"
	"errors"
	"time"
)

const MaxConcurrent = 3
const MaxQueued = 32
const LaneCAS = "cas"
const LaneRemote = "remote"

type queuedJob struct {
	id    uint64
	lane  string
	ready chan struct{}
	ctx   context.Context
}

// Enqueue reserves a bounded slot. A lane serializes operations that share
// storage or a target; different lanes may execute concurrently. Workers must
// call Finish exactly once even when WaitTurn returns cancellation.
func (m *Manager) Enqueue(parent context.Context, kind, label, lane string) (uint64, context.Context, <-chan struct{}, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopping {
		return 0, nil, nil, errors.New("任务调度器正在关闭")
	}
	if len(m.pending) >= MaxQueued {
		return 0, nil, nil, errors.New("任务队列已满（32 项）")
	}
	m.next++
	id := m.next
	ctx, cancel := context.WithCancel(parent)
	if m.cancels == nil {
		m.cancels = map[uint64]context.CancelFunc{}
	}
	m.cancels[id] = cancel
	ready := make(chan struct{})
	m.records = append(m.records, Record{ID: id, Kind: kind, Label: label, State: Queued, Cancellable: true})
	m.pending = append(m.pending, queuedJob{id, lane, ready, ctx})
	m.workers.Add(1)
	m.dispatch()
	m.prune()
	m.persist()
	return id, ctx, ready, nil
}
func (m *Manager) dispatch() {
	if m.stopping {
		return
	}
	if m.running == nil {
		m.running = map[uint64]string{}
	}
	for len(m.running) < MaxConcurrent {
		index := -1
		for i, j := range m.pending {
			if j.ctx.Err() != nil {
				continue
			}
			blocked := false
			for _, lane := range m.running {
				if j.lane != "" && lane == j.lane {
					blocked = true
					break
				}
			}
			if !blocked {
				index = i
				break
			}
		}
		if index < 0 {
			return
		}
		j := m.pending[index]
		m.pending = append(m.pending[:index], m.pending[index+1:]...)
		m.running[j.id] = j.lane
		for i := range m.records {
			r := &m.records[i]
			if r.ID == j.id {
				r.State = Running
				r.Started = time.Now()
				m.log(*r)
				break
			}
		}
		close(j.ready)
	}
}
func (m *Manager) releaseSlot(id uint64) {
	delete(m.running, id)
	for i, j := range m.pending {
		if j.id == id {
			m.pending = append(m.pending[:i], m.pending[i+1:]...)
			break
		}
	}
	m.dispatch()
}
func WaitTurn(ctx context.Context, ready <-chan struct{}) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-ready:
		return ctx.Err()
	}
}
func (m *Manager) ActiveCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, r := range m.records {
		if active(r.State) {
			count++
		}
	}
	return count
}
