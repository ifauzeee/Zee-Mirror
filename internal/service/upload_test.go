package service

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"zee-mirror/internal/domain"
	"zee-mirror/internal/queue"
)

func TestUploadFile_ReportsProgressAndStops(t *testing.T) {
	s, _ := newFixesService(t)
	path := filepath.Join(t.TempDir(), "a.bin")
	require.NoError(t, os.WriteFile(path, make([]byte, 100_000), 0o600))
	ctx, cancel := context.WithCancel(context.Background())
	task := &Task{Task: domain.Task{ID: "a", Status: StatusUploading, Ctx: ctx}}
	file := uploadFile{path: path, ctx: ctx, onRead: s.uploadProgress(task, 100_000)}

	name, reader, err := file.UploadData()
	require.NoError(t, err)
	require.Equal(t, "a.bin", name)
	n, err := io.Copy(io.Discard, reader)
	require.NoError(t, err)
	require.Equal(t, int64(100_000), n)
	require.Equal(t, int64(100_000), task.UploadedSize)
	require.InDelta(t, 100, task.Progress, 0.01)
	require.NoError(t, reader.(io.Closer).Close())

	_, reader, err = file.UploadData()
	require.NoError(t, err)
	defer reader.(io.Closer).Close()
	cancel()
	_, err = reader.Read(make([]byte, 10))
	require.ErrorIs(t, err, context.Canceled)
}

func TestGenerateThumbnail(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	var seconds []string
	execCommand = func(ctx context.Context, _ string, args ...string) *exec.Cmd {
		seconds = append(seconds, args[1])
		if args[1] == "5" { // like ffmpeg after the end of the video: no error, no file
			return exec.CommandContext(ctx, "true")
		}
		return exec.CommandContext(ctx, "touch", args[len(args)-2])
	}

	root := t.TempDir()
	dir := filepath.Join(root, "downloads")
	require.NoError(t, os.Mkdir(dir, 0o750))
	thumb, err := GenerateThumbnail(context.Background(), filepath.Join(dir, "v.mp4"), dir, 320)
	require.NoError(t, err)
	require.FileExists(t, thumb)
	require.Equal(t, []string{"5", "0"}, seconds)

	_, err = GenerateThumbnail(context.Background(), filepath.Join(root, "downloads-other", "v.mp4"), dir, 320)
	require.ErrorIs(t, err, domain.ErrUnauthorized)
}

func TestRemoveSymlinks(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sub", "real"), nil, 0o600))
	require.NoError(t, os.Symlink("/etc", filepath.Join(dir, "folder")))
	require.NoError(t, os.Symlink("/etc/passwd", filepath.Join(dir, "sub", "file")))

	require.NoError(t, removeSymlinks(dir))
	require.FileExists(t, filepath.Join(dir, "sub", "real"))
	require.FileExists(t, "/etc/passwd")
	for _, link := range []string{"folder", "sub/file"} {
		_, err := os.Lstat(filepath.Join(dir, link))
		require.ErrorIs(t, err, os.ErrNotExist)
	}
}

func TestWorker_EmptiesTheQueueOnOneSignal(t *testing.T) {
	_, _, tm := newTestScheduler(5)
	tm.Semaphore = make(chan struct{}, 1)
	ran := make(chan string, 3)
	tm.ProcessTaskFunc = func(task *Task) { ran <- task.ID }
	for _, id := range []string{"a", "b", "c"} {
		tm.Queue.Enqueue(&Task{Task: domain.Task{ID: id, Status: StatusQueued, Ctx: context.Background()}}, queue.PriorityNormal)
	}
	tm.QueueSignal <- struct{}{}
	go tm.worker()
	defer close(tm.ShutdownChan)
	for _, want := range []string{"a", "b", "c"} {
		select {
		case got := <-ran:
			require.Equal(t, want, got)
		case <-time.After(5 * time.Second):
			t.Fatalf("task %s was never started", want)
		}
	}
}

func TestSaveSetting_OnlyAppliesWhatWasStored(t *testing.T) {
	s, _ := newFixesService(t)
	applied := false
	require.NoError(t, s.saveSetting(context.Background(), "k", "v", func() { applied = true }))
	require.True(t, applied)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.Error(t, s.saveSetting(ctx, "k", "w", func() { t.Error("applied although it was not saved") }))
}
