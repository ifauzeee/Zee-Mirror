package download

import (
	"net/http"
	"net/http/httptest"
	"testing"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/stretchr/testify/require"

	"zee-mirror/internal/config"
	"zee-mirror/internal/database"
	"zee-mirror/internal/downloader"
	"zee-mirror/internal/service"
)

func TestQueuePlaylist_KeepsTheOptions(t *testing.T) {
	old := playlistItemDelay
	t.Cleanup(func() { playlistItemDelay = old })
	playlistItemDelay = 0
	db, err := database.NewDB("sqlite", t.TempDir(), "", "../../migrations")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"message_id":1,"chat":{"id":1}}}`))
	}))
	t.Cleanup(srv.Close)
	bot, err := tgbotapi.NewBotAPIWithOptions("1:x", tgbotapi.WithAPIEndpoint(srv.URL+"/bot%s/%s"), tgbotapi.WithHTTPClient(srv.Client()))
	require.NoError(t, err)

	const userID = 1
	cfg := &config.Config{OwnerID: userID, MaxConcurrentDownloads: 1, DownloadDir: t.TempDir()}
	auth := service.NewAuthService(cfg, db, db)
	s := &service.BotService{
		Bot: bot, Config: cfg, DB: db, SettingsRepo: db, Auth: auth, Settings: service.NewSettings(),
		TaskManager:  service.NewTaskManager(bot, cfg, func(*service.Task) {}, func(int64, bool) {}, db, db.DB, auth),
		BatchManager: &service.BatchManager{Batches: map[string]*service.BatchTask{}},
	}
	list := &downloader.PlaylistMetadata{Title: "list", Entries: []downloader.PlaylistEntry{{ID: "a", Title: "A"}, {URL: "https://a/b"}}}
	queued := func(request service.NewTask) map[string]*service.Task {
		request.UserID, request.ChatID, request.Type = userID, userID, service.TypeYTDLP
		clear(s.TaskManager.Tasks)
		queuePlaylist(s, list, request)
		tasks := map[string]*service.Task{}
		for _, task := range s.TaskManager.Tasks {
			tasks[task.FileName] = task
		}
		return tasks
	}

	tasks := queued(service.NewTask{Zip: true, Password: "pw", Quality: "720p"})
	require.Len(t, tasks, 3)
	require.Equal(t, 2, tasks["list"].PlaylistCount)
	first := tasks["A"]
	require.Equal(t, "https://www.youtube.com/watch?v=a", first.URL)
	require.True(t, first.Zip)
	require.Equal(t, "pw", first.Password)
	require.Equal(t, "720p", first.Quality)
	require.Equal(t, "https://a/b", tasks["video_2"].URL)

	tasks = queued(service.NewTask{FileName: "trip"})
	require.Contains(t, tasks, "01 trip")
	require.Contains(t, tasks, "02 trip", "videos must not overwrite each other")
}
