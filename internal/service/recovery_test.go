package service

import (
	"context"
	"testing"

	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/stretchr/testify/require"

	"zee-mirror/internal/config"
	"zee-mirror/internal/database"
	"zee-mirror/internal/domain"
)

func TestRestart_KeepsTaskFields(t *testing.T) {
	db, err := database.NewDB("sqlite", t.TempDir(), "", "../../migrations")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	saved := &Task{DB: db, Task: domain.Task{
		ID: "t1", Type: TypeYTDLP, Status: StatusDownloading, URL: "https://example.com/v",
		FileName: "v.mp4", OrigFileName: "video", Quality: "720", SubtitleLangs: "id,en", Hardsub: true,
		Dest: "a:", Dest2: "b:", ChatID: 1, UserID: 2, MessageID: 3, ReplyMessageID: 4,
		PlaylistIndex: 5, PlaylistCount: 6, Zip: true, RetryCount: 1,
	}}
	require.NoError(t, saved.SaveToDB())
	require.NoError(t, db.SetNotifyURLByUser(ctx, 2, "https://hook.example/x"))
	require.NoError(t, saved.SaveToDB())

	old := &Task{DB: db, Task: domain.Task{ID: "t2", Type: TypeMirror, Status: StatusExpired}}
	require.NoError(t, old.SaveToDB())

	// No workers, so the loaded tasks stay as they came from the database.
	tm := NewTaskManager(nil, &config.Config{MaxRetries: 9}, nil, nil, db, nil, nil)
	t.Cleanup(func() { close(tm.ShutdownChan) })

	require.Nil(t, tm.GetTask("t2"), "an expired task must not run again")
	got := tm.GetTask("t1")
	require.NotNil(t, got)
	want := domain.Task{
		ID: "t1", Type: TypeYTDLP, Status: StatusDownloading, URL: "https://example.com/v",
		FileName: "v.mp4", OrigFileName: "video", Quality: "720", SubtitleLangs: "id,en", Hardsub: true,
		Dest: "a:", Dest2: "b:", ChatID: 1, UserID: 2, MessageID: 3, ReplyMessageID: 4,
		PlaylistIndex: 5, PlaylistCount: 6, Zip: true, RetryCount: 1,
		NotifyURL: "https://hook.example/x", MaxRetries: 9,
	}
	require.Equal(t, want.GetSnapshot(), got.GetSnapshot())
	require.Equal(t, 9, got.MaxRetries)
}

func TestProcessTask_PlaylistParentEndsAfterRestart(t *testing.T) {
	_, _, tm := newTestScheduler(5)
	s := &BotService{TaskManager: tm, Config: &config.Config{}}
	task := &Task{Task: domain.Task{ID: "p1", Type: TypePlaylist, Status: StatusDownloading, URL: "https://example.com/v"}}
	tm.Tasks[task.ID] = task
	s.processTask(task)
	require.Equal(t, StatusExpired, task.Status)
	require.Empty(t, tm.GetActiveTasks())
}
