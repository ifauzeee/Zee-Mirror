package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stretchr/testify/require"

	"zee-mirror/internal/domain"
	apperrors "zee-mirror/internal/errors"
)

func TestTelegramClient_FilesGetMoreTime(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(200 * time.Millisecond) }))
	defer srv.Close()
	c := telegramClient{normal: &http.Client{Timeout: 50 * time.Millisecond}, files: srv.Client()}
	do := func(method, contentType string) error {
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/botX/"+method, nil)
		require.NoError(t, err)
		req.Header.Set("Content-Type", contentType)
		resp, err := c.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
		return err
	}
	require.Error(t, do("sendMessage", "application/x-www-form-urlencoded"))
	require.NoError(t, do("getFile", "application/x-www-form-urlencoded"))
	require.NoError(t, do("sendVideo", "multipart/form-data; boundary=x"))
}

// newLocalFileService imitates a local Bot API, which keeps files in a folder named after the token.
func newLocalFileService(t *testing.T) (s *BotService, token, stored string) {
	t.Helper()
	s, _ = newFixesService(t)
	token = "123456789:" + strings.Repeat("a", 35)
	stored = filepath.Join(t.TempDir(), token, "file_0.mp4")
	require.NoError(t, os.MkdirAll(filepath.Dir(stored), 0o750))
	require.NoError(t, os.WriteFile(stored, []byte("video"), 0o600))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"result":{"file_id":"F","file_size":5,"file_path":"` + stored + `","message_id":1,"chat":{"id":1}}}`))
	}))
	t.Cleanup(srv.Close)
	s.Bot = &tgbotapi.BotAPI{Token: token, Client: srv.Client()}
	s.Bot.SetAPIEndpoint(srv.URL + "/bot%s/%s")
	s.Config.TGGetFileTimeout = 5
	s.Config.DownloadDir = t.TempDir()
	return s, token, stored
}

func TestTelegramTask_NeverStoresToken(t *testing.T) {
	s, token, stored := newLocalFileService(t)
	require.NoError(t, os.Remove(stored))
	require.NoError(t, os.Mkdir(stored, 0o750)) // exists, but is not a file

	task := &Task{Task: domain.Task{ID: "a", URL: "tgfileid://F", Type: TypeMirror, Ctx: context.Background()}, DB: s.DB}
	s.downloadTelegramTask(task, "F", t.TempDir())

	require.Equal(t, StatusFailed, task.Status)
	require.Equal(t, "tgfileid://F", task.URL)
	require.NotContains(t, task.Error, token)
	task.SetError("open " + stored)
	require.Contains(t, task.Error, "<token>")
}

func TestDownloadTelegramFile_UsesOwnFolder(t *testing.T) {
	s, token, _ := newLocalFileService(t)
	path, err := s.DownloadTelegramFile("F", "-y.mp4")
	require.NoError(t, err)
	require.NotContains(t, path, token)
	require.Equal(t, "y.mp4", filepath.Base(path), "a leading - would be an ffmpeg option")
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "video", string(content))

	dir := filepath.Dir(path)
	old := time.Now().Add(-25 * time.Hour)
	require.NoError(t, os.Chtimes(dir, old, old))

	task := &Task{Task: domain.Task{ID: "a", URL: "file://" + path, Status: StatusQueued}}
	s.TaskManager.Tasks["a"] = task
	s.performDiskCleanup()
	require.DirExists(t, dir, "a queued upload still needs the file")
	task.SetStatus(StatusCompleted)
	s.performDiskCleanup()
	require.NoDirExists(t, dir)
}

func TestQuota_AppliesToEveryTask(t *testing.T) {
	s, _ := newFixesService(t)
	s.TaskManager.Auth = s.Auth
	s.TaskManager.DB = s.DB
	s.TaskManager.DownloadDir = t.TempDir()
	ctx := context.Background()
	require.NoError(t, s.DB.Upsert(ctx, domain.User{ID: 50, Role: RoleAuthorized}))
	require.NoError(t, s.DB.SetLimits(ctx, 50, 2, -1))

	batch := s.createBatchTask(&BatchOptions{Name: "b", URLs: []string{"https://a/1", "https://a/2", "https://a/3"}, Priority: 5}, 1, 50)
	require.Len(t, batch.SubTasks, 2)
	require.Len(t, batch.URLs, 2)

	create := func(user int64, dests ...string) (*Task, error) {
		return s.TaskManager.CreateTask(NewTask{Type: TypeMirror, URL: "https://a/1", FileName: "a", ChatID: 1, UserID: user, Dests: dests})
	}
	_, err := create(50)
	require.ErrorIs(t, err, apperrors.ErrQuotaExceeded)
	_, err = s.TaskManager.CreatePlaylistSubTask(batch.SubTasks[0], NewTask{Type: TypeYTDLP, URL: "https://a/1"}, 1, 1)
	require.ErrorIs(t, err, apperrors.ErrQuotaExceeded)
	_, err = create(0)
	require.NoError(t, err, "the web dashboard has no user")
	task, err := create(ownerID, "gdrive:/A", "s3:/B")
	require.NoError(t, err)
	require.Equal(t, "gdrive:/A", task.Dest)
	require.Equal(t, "s3:/B", task.Dest2)

	parent, err := s.TaskManager.CreatePlaylistParentTask(NewTask{URL: "https://a/1", FileName: "p", ChatID: 1, UserID: ownerID, Dests: []string{"gdrive:/P"}}, 1)
	require.NoError(t, err)
	video, err := s.TaskManager.CreatePlaylistSubTask(parent, NewTask{Type: TypeYTDLP, URL: "https://a/1", FileName: "a", Quality: "720p", Zip: true}, 1, 1)
	require.NoError(t, err)
	require.Equal(t, "gdrive:/P", video.Dest)
	require.Equal(t, "720p", video.Quality)
	require.True(t, video.Zip)
}
