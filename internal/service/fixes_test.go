package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/stretchr/testify/require"

	"zee-mirror/internal/config"
	"zee-mirror/internal/database"
	"zee-mirror/internal/domain"
)

const (
	ownerID = int64(1)
	adminID = int64(2)
	aliceID = int64(3)
	bobID   = int64(4)
)

// newFakeTelegram rejects MarkdownV2 texts that contain "BROKEN" and records what was accepted.
func newFakeTelegram(t *testing.T) (*tgbotapi.BotAPI, *[]string) {
	t.Helper()
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		text := r.FormValue("text")
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"is_bot":true,"first_name":"b","username":"b"}}`))
		case r.FormValue("parse_mode") != "" && strings.Contains(text, "BROKEN"):
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: can't parse entities: x"}`))
		case strings.Contains(r.FormValue("reply_parameters"), `"message_id":5`) && !strings.Contains(r.FormValue("reply_parameters"), `"allow_sending_without_reply":true`):
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: message to be replied not found"}`))
		default:
			sent = append(sent, text)
			_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":7,"chat":{"id":1,"type":"private"},"date":1}}`))
		}
	}))
	t.Cleanup(srv.Close)
	bot, err := tgbotapi.NewBotAPIWithOptions("1:x", tgbotapi.WithAPIEndpoint(srv.URL+"/bot%s/%s"), tgbotapi.WithHTTPClient(srv.Client()))
	require.NoError(t, err)
	return bot, &sent
}

func newFixesService(t *testing.T) (*BotService, *[]string) {
	t.Helper()
	db, err := database.NewDB("sqlite", t.TempDir(), "", "../../migrations")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	for id, role := range map[int64]string{adminID: RoleAdmin, aliceID: RoleAuthorized, bobID: RoleAuthorized} {
		require.NoError(t, db.Upsert(context.Background(), domain.User{ID: id, Username: "u", Role: role}))
	}

	_, _, tm := newTestScheduler(5)
	cfg := &config.Config{OwnerID: ownerID}
	bot, sent := newFakeTelegram(t)
	return &BotService{
		TaskManager: tm, Config: cfg, Bot: bot, DB: db, Auth: NewAuthService(cfg, db, db),
		Settings: NewSettings(), BatchManager: &BatchManager{Batches: map[string]*BatchTask{}},
	}, sent
}

func TestSend_FallsBackToPlainText(t *testing.T) {
	s, sent := newFixesService(t)
	msg := tgbotapi.NewMessage(1, `BROKEN (5/5) \- done\.`)
	msg.ParseMode = MarkdownV2
	_, err := s.Send(msg)
	require.NoError(t, err)

	edit := tgbotapi.NewEditMessageText(1, 7, "BROKEN edit")
	edit.ParseMode = MarkdownV2
	_, err = s.Send(edit)
	require.NoError(t, err)
	require.Equal(t, []string{"BROKEN (5/5) - done.", "BROKEN edit"}, *sent)
}

func TestReply_WorksAfterTheCommandWasDeleted(t *testing.T) {
	s, sent := newFixesService(t)
	s.Reply(&tgbotapi.Message{MessageID: 5, Chat: tgbotapi.Chat{ID: 1}}, "answer")
	require.Equal(t, []string{"answer"}, *sent)
}

func TestCancelTaskFor_OnlyOwnerOrAdmin(t *testing.T) {
	s, _ := newFixesService(t)
	add := func(id string) {
		s.TaskManager.Tasks[id] = &Task{Task: domain.Task{ID: id, GID: "gid-" + id, UserID: aliceID, Status: StatusDownloading}}
	}
	add("a")
	require.ErrorIs(t, s.cancelTaskFor(bobID, "a"), domain.ErrUnauthorized)
	require.ErrorIs(t, s.cancelTaskFor(bobID, "gid-a"), domain.ErrUnauthorized)
	require.Equal(t, StatusDownloading, s.TaskManager.Tasks["a"].Status)
	require.NoError(t, s.cancelTaskFor(aliceID, "gid-a"))
	for _, id := range []int64{adminID, ownerID} {
		add("b")
		require.NoError(t, s.cancelTaskFor(id, "b"))
	}
	require.ErrorIs(t, s.cancelTaskFor(aliceID, ""), domain.ErrNotFound, "a task without a GID must not match an empty one")
}

func TestBatchCancel_OnlyOwnerOrAdmin(t *testing.T) {
	s, _ := newFixesService(t)
	batch := &BatchTask{ID: "b1", UserID: aliceID, Status: StatusDownloading, SubTasks: []*Task{{Task: domain.Task{ID: "b1_0"}}}}
	s.BatchManager.Batches["b1"] = batch
	message := func(from int64) *tgbotapi.Message {
		return &tgbotapi.Message{From: &tgbotapi.User{ID: from}, Chat: tgbotapi.Chat{}}
	}
	s.HandleCancel(message(bobID), "b1")
	s.HandleCancel(message(bobID), "b1_0")
	require.Equal(t, StatusDownloading, batch.Status)
	require.NotEqual(t, StatusCancelled, batch.SubTasks[0].Status)
}

func TestSettings_OnlyAdminChangesSharedOnes(t *testing.T) {
	s, _ := newFixesService(t)
	press := func(from int64, action string) {
		s.HandleSettingsCallback(&tgbotapi.CallbackQuery{From: &tgbotapi.User{ID: from}, Message: &tgbotapi.Message{}}, []string{"settings", action})
	}
	press(aliceID, "auto_delete")
	require.True(t, s.Settings.AutoDeleteMessages)
	press(aliceID, "lang_en")
	require.Equal(t, "en", s.GetUserLanguage(aliceID))
	press(adminID, "auto_delete")
	require.False(t, s.Settings.AutoDeleteMessages)
}

func TestRunTask_PanicFailsOnlyThatTask(t *testing.T) {
	_, _, tm := newTestScheduler(5)
	tm.ProcessTaskFunc = func(*Task) { panic("boom") }
	task := &Task{Task: domain.Task{ID: "a", Status: StatusDownloading}}
	tm.runTask(task)
	require.Equal(t, StatusFailed, task.Status)
	tm.Wg.Wait()
}

func TestNewTaskID_FitsCancelCommandAndCleanup(t *testing.T) {
	id := newTaskID()
	require.Regexp(t, `^[0-9a-f]{12}$`, id)
	require.True(t, IsTaskDirName(id))
	require.True(t, IsTaskDirName(id+"_3"))
}

func TestFindDownloadedFile_TorrentFolder(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "Season 1"), 0o750))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "_zip"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "x.torrent"), []byte("x"), 0o600))
	require.Equal(t, filepath.Join(dir, "Season 1"), findDownloadedFile(dir, ""))
}

func TestTorrentBrowseKeyboard(t *testing.T) {
	files := make([]domain.TorrentFile, 20)
	for i := range files {
		files[i] = domain.TorrentFile{Index: i + 1, Name: strings.Repeat("é", 60)}
	}
	seen := 0
	for _, offset := range []int{0, 8, 16} {
		for _, row := range torrentBrowseKeyboard("en", "1a2b3c4d-5e6", files, []int{2}, offset).InlineKeyboard {
			for _, b := range row {
				require.LessOrEqual(t, len(*b.CallbackData), 64, "Telegram limit")
				require.Equal(t, strings.ToValidUTF8(b.Text, ""), b.Text)
				if strings.Contains(*b.CallbackData, ":toggle:") {
					seen++
				}
				if strings.Contains(*b.CallbackData, ":toggle:1a2b3c4d-5e6:2:") {
					require.Contains(t, b.Text, "✅")
				}
			}
		}
	}
	require.Equal(t, 20, seen, "every file is reachable")
}
