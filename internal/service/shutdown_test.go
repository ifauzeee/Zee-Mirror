package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"zee-mirror/internal/config"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/downloader"

	"github.com/stretchr/testify/require"
)

// stubbornEngine writes a partial file, then waits to be cancelled.
type stubbornEngine struct {
	started chan struct{}
	err     error
}

func (e *stubbornEngine) Download(ctx context.Context, task *domain.Task, dir string, _ func(downloader.ProgressUpdate)) error {
	if err := os.WriteFile(filepath.Join(dir, task.FileName), []byte("partial"), 0o600); err != nil {
		return err
	}
	task.FileName = "renamed-by-engine"
	close(e.started)
	<-ctx.Done()
	return e.err
}

func startStuckDownload(t *testing.T, engineErr error) (s *BotService, task *Task, file string, done chan struct{}) {
	t.Helper()
	_, _, tm := newTestScheduler(5)
	tm.DownloadDir = t.TempDir()
	s = &BotService{TaskManager: tm, Config: &config.Config{}}

	ctx, cancel := context.WithCancel(context.Background())
	task = &Task{Task: domain.Task{
		ID: "t1", Type: TypeMirror, Status: StatusQueued, URL: "https://example.com/a.bin",
		FileName: "a.bin", Ctx: ctx, CancelFunc: cancel, MaxRetries: 3,
	}}
	tm.Tasks[task.ID] = task

	engine := &stubbornEngine{started: make(chan struct{}), err: engineErr}
	done = make(chan struct{})
	tm.Wg.Add(1)
	go func() {
		defer close(done)
		defer tm.Wg.Done()
		s.executeDownloadEngine(engine, task)
	}()
	<-engine.started
	return s, task, filepath.Join(tm.DownloadDir, "t1", "a.bin"), done
}

func TestShutdown_KeepsRunningDownload(t *testing.T) {
	for name, engineErr := range map[string]error{
		"context error": context.Canceled,
		"killed tool":   errors.New("signal: killed"),
		"no error":      nil,
	} {
		t.Run(name, func(t *testing.T) {
			s, task, file, done := startStuckDownload(t, engineErr)
			s.Shutdown()
			<-done

			require.FileExists(t, file)
			require.Equal(t, StatusDownloading, task.Status, "a finished status would not be resumed")
			require.Equal(t, "a.bin", task.FileName, "resume must look for the same file")
		})
	}
}

func TestCancelTask_StillDeletesFiles(t *testing.T) {
	s, task, file, done := startStuckDownload(t, context.Canceled)
	require.True(t, s.TaskManager.CancelTask("t1"))
	<-done

	require.NoFileExists(t, file)
	require.Equal(t, StatusCancelled, task.Status)
}

func TestShutdown_KeepsTaskStoppedWhileUploading(t *testing.T) {
	_, _, tm := newTestScheduler(5)
	tm.DownloadDir = t.TempDir()
	s := &BotService{TaskManager: tm, Config: &config.Config{}}
	task := &Task{Task: domain.Task{ID: "t1", Type: TypeMirror, Status: StatusUploading}}
	dir := filepath.Join(tm.DownloadDir, "t1")
	require.NoError(t, os.MkdirAll(dir, 0o750))

	close(tm.ShutdownChan)
	s.failTask(task, "Upload failed: signal: killed")
	s.cleanupTask(task)
	require.Equal(t, StatusUploading, task.Status)
	require.DirExists(t, dir)

	task.SetStatus(StatusCompleted)
	s.cleanupTask(task)
	require.NoDirExists(t, dir, "a finished task is cleaned up even during shutdown")
}
