package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"zee-mirror/internal/config"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/queue"
	"zee-mirror/internal/repository/mocks"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// memSchedules keeps schedule status like the real table does.
type memSchedules struct {
	*mocks.MockRepository
	status  map[string]string
	rows    []domain.ScheduledTask
	doneErr error
}

func (m *memSchedules) GetPendingScheduled(context.Context) ([]domain.ScheduledTask, error) {
	var due []domain.ScheduledTask
	for _, r := range m.rows {
		if m.status[r.ID] == "" || m.status[r.ID] == "pending" {
			due = append(due, r)
		}
	}
	return due, nil
}

func (m *memSchedules) SetScheduledStatus(_ context.Context, id, status string) error {
	m.status[id] = status
	return nil
}

func (m *memSchedules) MarkScheduledDone(_ context.Context, id, _ string) error {
	if m.doneErr != nil {
		return m.doneErr
	}
	m.status[id] = "done"
	return nil
}

func newTestScheduler(burst int, rows ...domain.ScheduledTask) (*Scheduler, *memSchedules, *TaskManager) {
	db := new(mocks.MockRepository)
	db.On("Save", mock.Anything, mock.Anything).Return(nil).Maybe()
	repo := &memSchedules{MockRepository: db, status: map[string]string{}, rows: rows}
	tm := &TaskManager{
		Tasks:        map[string]*Task{},
		Queue:        queue.NewPriorityQueue(),
		QueueSignal:  make(chan struct{}, 10),
		ShutdownChan: make(chan struct{}),
		RateLimiter:  queue.NewUserRateLimiter(1, burst),
		Config:       &config.Config{},
		DB:           db,
	}
	return NewScheduler(repo, tm), repo, tm
}

func TestScheduler_CreatesRunnableTasks(t *testing.T) {
	for kind, want := range map[string]struct {
		taskType TaskType
		quality  string
	}{
		"mirror": {TypeMirror, ""},
		"zip":    {TypeMirror, ""},
		"unzip":  {TypeMirror, ""},
		"mp3":    {TypeYTDLP, "audio"},
		"audio":  {TypeYTDLP, "audio"},
		"video":  {TypeYTDLP, ""},
	} {
		s, repo, tm := newTestScheduler(5, domain.ScheduledTask{
			ID: "s1", TaskType: kind, URL: "https://example.com/a", Zip: kind == "zip", Unzip: kind == "unzip",
		})
		s.processDue(context.Background())

		require.Equal(t, "done", repo.status["s1"], kind)
		require.Len(t, tm.Tasks, 1, kind)
		for _, task := range tm.Tasks {
			require.Equal(t, want.taskType, task.Type, kind)
			require.Equal(t, want.quality, task.Quality, kind)
			require.Equal(t, kind == "zip", task.Zip, kind)
			require.Equal(t, kind == "unzip", task.Unzip, kind)
		}
	}
}

func TestScheduler_DoesNotRepeat(t *testing.T) {
	row := domain.ScheduledTask{ID: "s1", TaskType: "mirror", URL: "https://example.com/a"}

	t.Run("unknown type fails once", func(t *testing.T) {
		bad := row
		bad.TaskType = "nope"
		s, repo, tm := newTestScheduler(5, bad)
		s.processDue(context.Background())
		require.Equal(t, "failed", repo.status["s1"])
		require.Empty(t, tm.Tasks)
	})

	t.Run("lost done mark does not download twice", func(t *testing.T) {
		s, repo, tm := newTestScheduler(5, row)
		repo.doneErr = errors.New("db locked")
		s.processDue(context.Background())
		s.processDue(context.Background())
		require.Len(t, tm.Tasks, 1)
	})

	t.Run("rate limit is tried again", func(t *testing.T) {
		s, repo, tm := newTestScheduler(0, row)
		s.processDue(context.Background())
		require.Equal(t, "pending", repo.status["s1"])
		require.Empty(t, tm.Tasks)
	})
}

func TestScheduler_StopsOnShutdown(t *testing.T) {
	s, _, tm := newTestScheduler(5)
	stopped := make(chan struct{})
	go func() {
		s.run()
		close(stopped)
	}()
	close(tm.ShutdownChan)
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("scheduler still running after shutdown")
	}
}

func TestProcessTask_UnknownTypeFails(t *testing.T) {
	_, _, tm := newTestScheduler(5)
	s := &BotService{TaskManager: tm, Config: &config.Config{}}
	task := &Task{Task: domain.Task{ID: "t1", Type: "zip", Status: StatusQueued, URL: "https://example.com/a"}}
	s.processTask(task)
	require.Equal(t, StatusFailed, task.Status)
	require.Contains(t, task.Error, "zip")
}
