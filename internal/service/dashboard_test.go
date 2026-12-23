package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"zee-mirror/internal/domain"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
	"github.com/stretchr/testify/require"
)

func addTask(s *BotService, id string, chat, user int64) *Task {
	task := &Task{Task: domain.Task{ID: id, ChatID: chat, UserID: user, Status: StatusDownloading, CreatedAt: time.Now()}}
	s.TaskManager.Tasks[id] = task
	return task
}

func TestDashboard_ShowsOnlyOwnTasks(t *testing.T) {
	const group = -100
	s, _ := newBatchService(t, fakeEngine{})
	addTask(s, "alice", aliceID, aliceID)
	addTask(s, "bob", bobID, bobID)
	addTask(s, "group", group, bobID)

	ids := func(chat int64) string {
		tasks, _ := s.visibleTasks(chat)
		var ids []string
		for _, t := range tasks {
			ids = append(ids, t.ID)
		}
		return strings.Join(ids, " ")
	}
	require.Equal(t, "alice", ids(aliceID))
	require.ElementsMatch(t, []string{"bob", "group"}, strings.Fields(ids(bobID)))
	require.Equal(t, "group", ids(group))
	require.Len(t, strings.Fields(ids(adminID)), 3)
}

func TestDashboard_PageAfterTheLast(t *testing.T) {
	s, sent := newBatchService(t, fakeEngine{})
	for _, id := range []string{"a1", "a2", "a3", "a4", "a5", "a6"} {
		addTask(s, id, aliceID, aliceID)
	}
	s.TaskManager.StatusPages[aliceID] = 9
	s.UpdateSharedDashboard(aliceID, true)
	require.Contains(t, (*sent)[len(*sent)-1], "2/2")
	require.Equal(t, 1, s.TaskManager.StatusPages[aliceID])
}

func TestDashboard_WaitsWhenTelegramAsks(t *testing.T) {
	const chat = aliceID
	var mu sync.Mutex
	var calls []string
	answer := `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 60","parameters":{"retry_after":60}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		calls = append(calls, method)
		if method == "editMessageText" {
			_, _ = w.Write([]byte(answer))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"message_id":8,"chat":{"id":1}}}`))
	}))
	t.Cleanup(srv.Close)
	s, _ := newBatchService(t, fakeEngine{})
	bot, err := tgbotapi.NewBotAPIWithOptions("1:x", tgbotapi.WithAPIEndpoint(srv.URL+"/bot%s/%s"), tgbotapi.WithHTTPClient(srv.Client()))
	require.NoError(t, err)
	s.Bot = bot
	task := addTask(s, "a", chat, chat)
	s.TaskManager.LastStatusMsg[chat] = 7
	update := func() string {
		calls = nil
		task.Update(func() { task.Progress += 10 })
		s.UpdateSharedDashboard(chat, false)
		return strings.Join(calls, " ")
	}

	require.Equal(t, "editMessageText", update(), "a refused edit must not post a new message")
	require.Empty(t, update(), "no request until the time is over")

	answer = `{"ok":false,"error_code":400,"description":"Bad Request: message to edit not found"}`
	s.TaskManager.LastDashUpdateAt[chat] = time.Time{}
	require.Equal(t, "editMessageText sendMessage", update())
	require.Equal(t, 8, s.TaskManager.LastStatusMsg[chat])
}
