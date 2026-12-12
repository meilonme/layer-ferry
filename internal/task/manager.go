// Package task provides the task lifecycle and optional persistent history.
package task

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

type State string

const (
	Queued      State = "queued"
	Running     State = "running"
	Cancelling  State = "cancelling"
	Completed   State = "completed"
	Failed      State = "failed"
	Cancelled   State = "cancelled"
	Interrupted State = "interrupted"
)

type Record struct {
	ID                   uint64
	Kind, Label, Message string
	State                State
	Started, Ended       time.Time
	Downloaded, Reused   int64
	Processed, Total     int64
	Speed                float64
	Cancellable          bool
}
type Manager struct {
	mu         sync.Mutex
	next       uint64
	records    []Record
	cancels    map[uint64]context.CancelFunc
	history    History
	historyErr error
	logger     *slog.Logger
	lastSaved  time.Time
	workers    sync.WaitGroup
	pending    []queuedJob
	running    map[uint64]string
	stopping   bool
}
type History interface {
	LoadTasks() ([]Record, error)
	ReplaceTasks([]Record) error
}

// Restore is called before tasks start, with exclusive access to the data directory.
func (m *Manager) Restore(history History, logger *slog.Logger) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	records, err := history.LoadTasks()
	if err != nil {
		return err
	}
	m.history = history
	m.logger = logger
	m.records = records
	for i := range m.records {
		r := &m.records[i]
		if r.ID > m.next {
			m.next = r.ID
		}
		if active(r.State) {
			r.State = Interrupted
			r.Ended = time.Now()
			r.Cancellable = false
			r.Speed = 0
			r.Message = "上次运行中断；请检查目标状态后重新发起任务"
			m.log(*r)
		}
	}
	m.prune()
	m.persist()
	return m.historyErr
}

// Do not persist raw labels or error messages: network errors and input
// strings can contain secrets. Live session records still retain details.
func (m *Manager) persist() {
	if m.history == nil {
		return
	}
	snapshot := make([]Record, len(m.records))
	copy(snapshot, m.records)
	for i := range snapshot {
		r := &snapshot[i]
		r.Label = ""
		r.Message = ""
		r.Speed = 0
		r.Cancellable = false
		switch r.State {
		case Interrupted:
			r.Message = "上次运行中断；请重新发起任务"
		case Failed:
			r.Message = "任务失败（详细错误仅在当次会话显示）"
		case Completed:
			r.Message = "任务完成"
		case Cancelled:
			r.Message = "任务取消"
		}
	}
	m.historyErr = m.history.ReplaceTasks(snapshot)
	m.lastSaved = time.Now()
}
func (m *Manager) checkpoint() {
	if time.Since(m.lastSaved) >= 5*time.Second {
		m.persist()
	}
}
func (m *Manager) HistoryError() error { m.mu.Lock(); defer m.mu.Unlock(); return m.historyErr }
func (m *Manager) Wait()               { m.workers.Wait() }
func (m *Manager) log(r Record) {
	if m.logger != nil {
		m.logger.Info("task", "id", r.ID, "kind", r.Kind, "state", r.State, "downloaded", r.Downloaded, "reused", r.Reused, "processed", r.Processed, "total", r.Total)
	}
}

func (m *Manager) Begin(parent context.Context, kind, label string, cancellable bool) (uint64, context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	id := m.next
	ctx := parent
	if cancellable {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(parent)
		if m.cancels == nil {
			m.cancels = map[uint64]context.CancelFunc{}
		}
		m.cancels[id] = cancel
	}
	m.records = append(m.records, Record{ID: id, Kind: kind, Label: label, State: Running, Started: time.Now(), Cancellable: cancellable})
	m.workers.Add(1)
	m.prune()
	m.log(m.records[len(m.records)-1])
	m.persist()
	return id, ctx
}
func (m *Manager) prune() {
	for len(m.records) > 100 {
		found := -1
		for i, r := range m.records {
			if !active(r.State) {
				found = i
				break
			}
		}
		if found < 0 {
			return
		}
		m.records = append(m.records[:found], m.records[found+1:]...)
	}
}
func active(s State) bool { return s == Running || s == Cancelling || s == Queued }
func (m *Manager) Progress(id uint64, downloaded, reused int64, speed float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.records {
		r := &m.records[i]
		if r.ID == id && active(r.State) {
			r.Downloaded = downloaded
			r.Reused = reused
			r.Speed = speed
			m.checkpoint()
			return
		}
	}
}
func (m *Manager) TransferProgress(id uint64, processed, total int64, speed float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.records {
		r := &m.records[i]
		if r.ID == id && active(r.State) {
			r.Processed = processed
			r.Total = total
			r.Speed = speed
			m.checkpoint()
			return
		}
	}
}
func (m *Manager) Finish(id uint64, err error, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.records {
		r := &m.records[i]
		if r.ID != id || !active(r.State) {
			continue
		}
		r.State = Completed
		if errors.Is(err, context.Canceled) {
			r.State = Cancelled
		} else if err != nil {
			r.State = Failed
		}
		r.Ended = time.Now()
		r.Message = message
		r.Speed = 0
		r.Cancellable = false
		if cancel := m.cancels[id]; cancel != nil {
			cancel()
			delete(m.cancels, id)
		}
		m.log(*r)
		m.releaseSlot(id)
		defer m.workers.Done()
		break
	}
	m.prune()
	m.persist()
}
func (m *Manager) Cancel(id uint64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	cancel := m.cancels[id]
	if cancel == nil {
		return false
	}
	for i := range m.records {
		r := &m.records[i]
		if r.ID == id && (r.State == Running || r.State == Queued) {
			r.State = Cancelling
			cancel()
			m.log(*r)
			m.persist()
			return true
		}
	}
	return false
}
func (m *Manager) CancelAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopping = true
	for i := range m.records {
		r := &m.records[i]
		if r.State == Running || r.State == Queued {
			if cancel := m.cancels[r.ID]; cancel != nil {
				r.State = Cancelling
				cancel()
				m.log(*r)
			}
		}
	}
	m.persist()
}
func (m *Manager) Snapshot() []Record {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Record(nil), m.records...)
}
