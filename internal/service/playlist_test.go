package service

import (
	"testing"
	"time"

	"zee-mirror/internal/domain"

	"github.com/stretchr/testify/require"
)

func newTestPlaylist(t *testing.T, videos int) (tm *TaskManager, parent *Task, items []*Task) {
	t.Helper()
	_, _, tm = newTestScheduler(5)
	parent, err := tm.CreatePlaylistParentTask(NewTask{FileName: "list", URL: "https://a/list"}, videos)
	require.NoError(t, err)
	for i := range videos {
		item, err := tm.CreatePlaylistSubTask(parent, NewTask{Type: TypeYTDLP, URL: "https://a/v"}, i+1, videos)
		require.NoError(t, err)
		items = append(items, item)
	}
	return tm, parent, items
}

func TestPlaylist_CompletesAfterTheLastVideo(t *testing.T) {
	tm, parent, items := newTestPlaylist(t, 2)
	items[0].SetStatus(StatusCompleted)
	tm.playlistItemDone(items[0])
	require.Equal(t, StatusDownloading, parent.Status)
	require.InDelta(t, 50, parent.Progress, 0.1)
	items[1].SetError("gone")
	tm.playlistItemDone(items[1])
	require.Equal(t, StatusCompleted, parent.Status)

	tm, parent, items = newTestPlaylist(t, 3)
	items[0].SetStatus(StatusCompleted)
	tm.playlistItemDone(items[0])
	tm.SetPlaylistTotal(parent, 1)
	require.Equal(t, StatusCompleted, parent.Status, "videos that were never added must not be waited for")
}

func TestCancelTask_PlaylistCancelsVideos(t *testing.T) {
	tm, parent, items := newTestPlaylist(t, 2)
	items[0].SetStatus(StatusCompleted)
	var reported []string
	tm.OnCancel = func(task *Task) { reported = append(reported, task.ID) }

	require.True(t, tm.CancelTask(parent.ID))
	require.Equal(t, StatusCompleted, items[0].Status)
	require.Equal(t, StatusCancelled, items[1].Status)
	require.Error(t, items[1].Ctx.Err())
	require.ElementsMatch(t, []string{parent.ID, items[1].ID}, reported)
	require.Empty(t, tm.Tasks)

	_, err := tm.CreatePlaylistSubTask(parent, NewTask{URL: "https://a/v"}, 3, 3)
	require.ErrorIs(t, err, domain.ErrTaskCancelled)
}

func TestCreateTask_RejectsOtherSchemes(t *testing.T) {
	_, _, tm := newTestScheduler(5)
	for _, url := range []string{"", "/etc/passwd", "--config=x"} {
		_, err := tm.CreateTask(NewTask{Type: TypeMirror, URL: url})
		require.ErrorIs(t, err, domain.ErrInvalidInput, url)
	}
}

func TestMenus_ExpireByAge(t *testing.T) {
	s, _ := newFixesService(t)
	old := time.Now().Add(-2 * menuLifetime)
	tm := s.TaskManager
	tm.YTDLPSessions = map[string]*YTDLPSession{"old": {CreatedAt: old}, "new": {CreatedAt: time.Now()}}
	tm.TorrentSessions = map[string]*TorrentSession{"old": {CreatedAt: old}, "new": {CreatedAt: time.Now()}}
	tm.cleanupTerminalTasks()
	require.Len(t, tm.YTDLPSessions, 1)
	require.Contains(t, tm.TorrentSessions, "new")

	s.PathCache.Store("old", cachedPath{storedAt: old, path: "a"})
	id := s.StorePath("b")
	s.removeOldPaths()
	_, ok := s.GetPath("old")
	require.False(t, ok)
	path, ok := s.GetPath(id)
	require.True(t, ok)
	require.Equal(t, "b", path)
}
