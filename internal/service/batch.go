package service

import (
	"context"
	"sync"
	"time"
)

type BatchTask struct {
	CreatedAt   time.Time
	CompletedAt time.Time
	Ctx         context.Context
	ID          string
	Name        string
	Password    string
	Error       string
	RemoteURL   string
	DownloadDir string
	Status      TaskStatus
	CancelFunc  context.CancelFunc
	SubTasks    []*Task
	URLs        []string
	Mu          sync.RWMutex
	TotalSize   int64
	UserID      int64
	ChatID      int64
	Progress    float64
	Completed   int
	Failed      int
}

type BatchManager struct {
	Batches map[string]*BatchTask
	Mu      sync.RWMutex
}

func NewBatchManager() *BatchManager {
	return &BatchManager{Batches: make(map[string]*BatchTask)}
}

func (b *BatchTask) isCancelled() bool {
	b.Mu.RLock()
	defer b.Mu.RUnlock()
	return b.Status == StatusCancelled
}

func (b *BatchTask) SetStatus(status TaskStatus) {
	b.Mu.Lock()
	defer b.Mu.Unlock()
	// Cancel wins, mirroring the Task seam.
	if b.Status == StatusCancelled && status != StatusCancelled {
		return
	}
	b.Status = status
	if isTerminalStatus(status) {
		b.CompletedAt = time.Now()
	}
}

func (b *BatchTask) SetError(err string) {
	b.Mu.Lock()
	b.Error = err
	b.Mu.Unlock()
	b.SetStatus(StatusFailed)
}

// Cancel terminates the batch and its sub-tasks via context propagation,
// then records the terminal state. Idempotent: late completions cannot
// overwrite the cancellation.
func (b *BatchTask) Cancel() bool {
	if b.CancelFunc != nil {
		b.CancelFunc()
	}
	b.Mu.Lock()
	defer b.Mu.Unlock()
	if isTerminalStatus(b.Status) {
		return false
	}
	b.Status = StatusCancelled
	b.CompletedAt = time.Now()
	return true
}

func (m *BatchManager) subTaskOwner(taskID string) (userID int64, found bool) {
	m.Mu.RLock()
	defer m.Mu.RUnlock()

	for _, batch := range m.Batches {
		for _, sub := range batch.SubTasks {
			if sub.ID == taskID {
				return batch.UserID, true
			}
		}
	}
	return 0, false
}

func (m *BatchManager) CancelSubTask(taskID string) bool {
	m.Mu.RLock()
	defer m.Mu.RUnlock()

	for _, batch := range m.Batches {
		batch.Mu.RLock()
		for _, sub := range batch.SubTasks {
			if sub.ID == taskID {
				sub.Cancel(StatusCancelled)
				batch.Mu.RUnlock()
				return true
			}
		}
		batch.Mu.RUnlock()
	}
	return false
}
