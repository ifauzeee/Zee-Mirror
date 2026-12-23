package service

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zee-mirror/internal/config"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/downloader"
	"zee-mirror/internal/uploader"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/stretchr/testify/require"
)

// fakeEngine writes a small file, or runs download if it is set.
type fakeEngine struct {
	download func(ctx context.Context, task *domain.Task) error
}

func (e fakeEngine) Download(ctx context.Context, task *domain.Task, dir string, _ func(downloader.ProgressUpdate)) error {
	if e.download != nil {
		return e.download(ctx, task)
	}
	return os.WriteFile(filepath.Join(dir, "a.bin"), []byte("data"), 0o600)
}

func newBatchService(t *testing.T, engine fakeEngine) (*BotService, *[]string) {
	t.Helper()
	s, sent := newFixesService(t)
	s.SettingsRepo = s.DB
	s.Config = &config.Config{OwnerID: ownerID, RcloneDest: "gdrive:/Bot", IndexURL: "https://index.example"}
	s.RcloneUploader = uploader.NewRcloneUploader(s.Config)
	tm := s.TaskManager
	tm.DownloadDir, tm.Aria2Engine, tm.Semaphore = t.TempDir(), engine, make(chan struct{}, 2)
	tm.LastStatusMsg, tm.StatusPages, tm.LastTasksCount = map[int64]int{}, map[int64]int{}, map[int64]int{}
	tm.LastDashUpdateAt, tm.LastDashProgressSum = map[int64]time.Time{}, map[int64]float64{}
	return s, sent
}

func runTestBatch(s *BotService, urls ...string) *BatchTask {
	batch := s.createBatchTask(&BatchOptions{Name: "b", URLs: urls, Password: "secret"}, 0, ownerID)
	s.processBatchTask(batch)
	return batch
}

func TestParseBatchArguments_OptionsOnOneLine(t *testing.T) {
	opts := parseBatchArguments("-name My Files -z -p pw -priority 7\nhttps://a/1\nhttps://a/2 https://a/3")
	require.Equal(t, &BatchOptions{Name: "My Files", ZipAll: true, Password: "pw", Priority: 7, URLs: []string{"https://a/1", "https://a/2", "https://a/3"}}, opts)
}

func TestBatch_AllDownloadsFailed(t *testing.T) {
	s, sent := newBatchService(t, fakeEngine{download: func(context.Context, *domain.Task) error { return errors.New("no route") }})
	batch := runTestBatch(s, "https://a/1", "https://a/2")
	require.Equal(t, StatusFailed, batch.Status)
	require.Equal(t, 2, batch.Failed)
	require.Contains(t, (*sent)[len(*sent)-1], "Gagal")
	require.NoDirExists(t, batch.DownloadDir)
}

func TestBatch_ZipsAndUploadsWithoutShowingThePassword(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	var zipArgs string
	execCommand = func(ctx context.Context, _ string, args ...string) *exec.Cmd {
		zipArgs = strings.Join(args, " ")
		return exec.CommandContext(ctx, "true")
	}
	s, _ := newBatchService(t, fakeEngine{})
	batch := runTestBatch(s, "https://a/1")
	require.Equal(t, 1, batch.Completed)
	require.Contains(t, zipArgs, "-mem=AES256")
	require.NotContains(t, zipArgs, "secret")
	require.Contains(t, batch.Error, "upload gagal", "there is no rclone here, and the batch must not claim success")
	require.Equal(t, StatusFailed, batch.Status)
}

func TestBatch_CancelStopsDownloads(t *testing.T) {
	started := make(chan struct{}, 3)
	s, _ := newBatchService(t, fakeEngine{download: func(ctx context.Context, _ *domain.Task) error {
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}})
	batch := s.createBatchTask(&BatchOptions{Name: "b", URLs: []string{"https://a/1", "https://a/2", "https://a/3"}}, 0, ownerID)
	done := make(chan struct{})
	go func() { s.processBatchTask(batch); close(done) }()
	<-started
	<-started
	batch.Cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled batch did not stop")
	}
	require.Equal(t, StatusCancelled, batch.Status)
	require.Empty(t, started, "the third file must wait for a free slot")
	require.NoDirExists(t, batch.DownloadDir)
}

func TestCreateBatchedTasks_ReportsRejectedLinks(t *testing.T) {
	s, _ := newBatchService(t, fakeEngine{})
	s.TaskManager.StopDuplicate = true
	s.TaskManager.Auth = s.Auth // the owner may repeat finished downloads
	message := &tgbotapi.Message{From: &tgbotapi.User{ID: ownerID}}
	rejected := s.createBatchedTasks(message, []string{"https://a/1", "https://a/1", "https://a/2"})
	require.Len(t, rejected, 1)
	require.Contains(t, rejected[0], "https://a/1: ")
	require.Len(t, s.TaskManager.Tasks, 2)
}

func TestWithDiskSpace(t *testing.T) {
	oldUsage, oldEvery := diskUsage, diskCheckEvery
	t.Cleanup(func() { diskUsage, diskCheckEvery = oldUsage, oldEvery })
	diskCheckEvery = 5 * time.Millisecond
	calls := 0
	diskUsage = func(string) (*disk.UsageStat, error) {
		calls++
		if calls == 1 {
			return &disk.UsageStat{Total: 100 << 30, Free: 50 << 30}, nil
		}
		return &disk.UsageStat{Total: 100 << 30, Free: 1 << 30}, nil
	}
	s, _ := newBatchService(t, fakeEngine{})
	err := s.withDiskSpace(context.Background(), func(ctx context.Context, _ context.CancelCauseFunc) error {
		<-ctx.Done()
		return ctx.Err()
	})
	require.ErrorIs(t, err, errDiskFull, "work must stop when the disk fills up")

	err = s.withDiskSpace(context.Background(), func(context.Context, context.CancelCauseFunc) error {
		t.Error("must not start on a full disk")
		return nil
	})
	require.ErrorIs(t, err, errDiskFull)
}
