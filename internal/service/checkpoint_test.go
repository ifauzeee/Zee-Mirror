package service

import (
	"context"
	"errors"
	"testing"
	"time"

	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/stretchr/testify/require"

	"zee-mirror/internal/config"
	"zee-mirror/internal/database"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/downloader"
	"zee-mirror/internal/recovery"
)

type engineFunc func(task *domain.Task) error

func (f engineFunc) Download(_ context.Context, task *domain.Task, _ string, _ func(downloader.ProgressUpdate)) error {
	return f(task)
}

func TestProcessTask_StopsCheckpoints(t *testing.T) {
	db, err := database.NewDB("sqlite", t.TempDir(), "", "../../migrations")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	run := func(t *testing.T, id string, download func(tm *TaskManager) error) *domain.TaskCheckpoint {
		_, _, tm := newTestScheduler(5)
		tm.DownloadDir = t.TempDir()
		tm.CheckpointManager = recovery.NewCheckpointManager(db)
		tm.Aria2Engine = engineFunc(func(*domain.Task) error { return download(tm) })
		s := &BotService{TaskManager: tm, Config: &config.Config{}}

		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		task := &Task{Task: domain.Task{
			ID: id, Type: TypeTorrent, Status: StatusQueued, URL: "magnet:?xt=x", Ctx: ctx, CancelFunc: cancel, MaxRetries: 3,
		}}
		require.NoError(t, db.Save(ctx, domain.TaskRecord{ID: id, URL: task.URL, CreatedAt: time.Now()}))
		tm.Tasks[id] = task
		s.processTask(task)

		cp, err := tm.CheckpointManager.GetCheckpoint(id)
		require.NoError(t, err)
		return cp
	}

	t.Run("retry keeps the last progress", func(t *testing.T) {
		// The interval is 30s, so a checkpoint right after the attempt means its saver stopped.
		require.NotNil(t, run(t, "retry", func(*TaskManager) error { return errors.New("connection reset") }))
	})
	t.Run("finished", func(t *testing.T) {
		require.Nil(t, run(t, "finished", func(*TaskManager) error { return nil }))
	})
	t.Run("cancelled", func(t *testing.T) {
		require.Nil(t, run(t, "cancelled", func(tm *TaskManager) error {
			tm.CancelTask("cancelled")
			return context.Canceled
		}))
	})
}
