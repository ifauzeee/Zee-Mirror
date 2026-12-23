package database

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"zee-mirror/internal/domain"

	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "modernc.org/sqlite"
)

func setupTestDB(t *testing.T) (*DB, string) {
	tempDir, err := os.MkdirTemp("", "zee-mirror-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}

	db, err := NewDB("sqlite", tempDir, "", "../../migrations")
	if err != nil {
		_ = os.RemoveAll(tempDir)
		t.Fatalf("failed to create test db: %v", err)
	}

	return db, tempDir
}

func TestUserOperations(t *testing.T) {
	db, tempDir := setupTestDB(t)
	defer func() { _ = os.RemoveAll(tempDir) }()
	defer func() { _ = db.Close() }()

	ctx := context.Background()
	userID := int64(12345)
	username := "testuser"
	role := "authorized"

	err := db.Upsert(ctx, domain.User{
		ID:                userID,
		Username:          username,
		Role:              role,
		CreatedAt:         time.Now(),
		MaxDailyTasks:     -1,
		MaxDailyBandwidth: -1,
	})
	if err != nil {
		t.Errorf("Upsert failed: %v", err)
	}

	user, err := db.GetByID(ctx, userID)
	if err != nil {
		t.Errorf("GetByID failed: %v", err)
	}
	if user.Username != username || user.Role != role {
		t.Errorf("GetByID got %s, %s; want %s, %s", user.Username, user.Role, username, role)
	}

	newRole := "admin"
	err = db.SetRole(ctx, userID, newRole)
	if err != nil {
		t.Errorf("SetRole failed: %v", err)
	}

	user, _ = db.GetByID(ctx, userID)
	if user.Role != newRole {
		t.Errorf("SetRole failed to update role, got %s want %s", user.Role, newRole)
	}

	count, err := db.GetCount(ctx)
	if err != nil {
		t.Errorf("GetCount failed: %v", err)
	}
	if count != 1 {
		t.Errorf("GetCount got %d, want 1", count)
	}

	users, err := db.GetAll(ctx)
	if err != nil {
		t.Errorf("GetAll failed: %v", err)
	}
	if len(users) != 1 {
		t.Errorf("GetAll got %d users, want 1", len(users))
	}
}

func TestTaskOperations(t *testing.T) {
	db, tempDir := setupTestDB(t)
	defer func() { _ = os.RemoveAll(tempDir) }()
	defer func() { _ = db.Close() }()

	ctx := context.Background()
	task := domain.TaskRecord{
		ID:        "task123",
		GID:       "gid123",
		Type:      "mirror",
		Status:    "downloading",
		URL:       "http://example.com/file.zip",
		FileName:  "file.zip",
		ChatID:    111,
		UserID:    222,
		CreatedAt: time.Now(),
	}

	err := db.Save(ctx, task)
	if err != nil {
		t.Errorf("Save task failed: %v", err)
	}

	gotTask, err := db.GetTaskByID(ctx, task.ID)
	if err != nil {
		t.Errorf("GetTaskByID failed: %v", err)
	}
	if gotTask.ID != task.ID || gotTask.Status != task.Status {
		t.Errorf("GetTaskByID returned wrong task: %+v", gotTask)
	}

	newStatus := "completed"
	err = db.UpdateStatus(ctx, task.ID, newStatus, "")
	if err != nil {
		t.Errorf("UpdateStatus failed: %v", err)
	}

	gotTask, _ = db.GetTaskByID(ctx, task.ID)
	if gotTask.Status != newStatus {
		t.Errorf("UpdateStatus failed to update status, got %s want %s", gotTask.Status, newStatus)
	}

	activeTasks, err := db.GetActive(ctx)
	if err != nil {
		t.Errorf("GetActive failed: %v", err)
	}
	if len(activeTasks) != 0 {
		t.Errorf("GetActive got %d tasks, want 0", len(activeTasks))
	}
}

func TestSettingsOperations(t *testing.T) {
	db, tempDir := setupTestDB(t)
	defer func() { _ = os.RemoveAll(tempDir) }()
	defer func() { _ = db.Close() }()

	ctx := context.Background()
	key := "test_key"
	val := "test_val"

	err := db.Set(ctx, key, val)
	if err != nil {
		t.Errorf("Set setting failed: %v", err)
	}

	gotVal, err := db.Get(ctx, key)
	if err != nil {
		t.Errorf("Get setting failed: %v", err)
	}
	if gotVal != val {
		t.Errorf("Get setting got %s, want %s", gotVal, val)
	}
}

func TestSetNotifyURLByUser(t *testing.T) {
	db, tempDir := setupTestDB(t)
	defer func() { _ = os.RemoveAll(tempDir) }()
	defer func() { _ = db.Close() }()
	ctx := context.Background()

	active := domain.TaskRecord{ID: "n1", Status: "downloading", ChatID: 1, UserID: 300}
	done := domain.TaskRecord{ID: "n2", Status: "completed", ChatID: 1, UserID: 300}
	other := domain.TaskRecord{ID: "n3", Status: "downloading", ChatID: 2, UserID: 301}
	for _, tr := range []domain.TaskRecord{active, done, other} {
		if err := db.Save(ctx, tr); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}

	if err := db.SetNotifyURLByUser(ctx, 300, "https://hook.example/x"); err != nil {
		t.Fatalf("SetNotifyURLByUser: %v", err)
	}

	got, err := db.GetTaskByID(ctx, "n1")
	if err != nil || got.NotifyURL != "https://hook.example/x" {
		t.Errorf("active task notify = (%q, %v), want url", got.NotifyURL, err)
	}
	got, _ = db.GetTaskByID(ctx, "n3")
	if got.NotifyURL != "" {
		t.Errorf("other user task should be untouched, got %q", got.NotifyURL)
	}
	// terminal task n2 not selected, and Save of a record without notify must not wipe it on conflict
	again := domain.TaskRecord{ID: "n1", Status: "downloading", ChatID: 1, UserID: 300}
	_ = db.Save(ctx, again)
	got, _ = db.GetTaskByID(ctx, "n1")
	if got.NotifyURL != "https://hook.example/x" {
		t.Errorf("Save overwrote notify_url: %q", got.NotifyURL)
	}
}

func TestScheduledTasksAreRemovedWithTheirUserAndWithAge(t *testing.T) {
	db, err := NewDB("sqlite", t.TempDir(), "", "../../migrations")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	for id, user := range map[string]int64{"gone-user": 1, "kept": 2, "waiting-old": 2, "done-old": 2, "done-new": 2} {
		st := domain.ScheduledTask{ID: id, UserID: user, TaskType: "mirror", URL: "https://example.com/a", ScheduledAt: time.Now().Format(time.RFC3339)}
		if err = db.SaveScheduled(ctx, st); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"done-old", "done-new"} {
		if err = db.MarkScheduledDone(ctx, id, "t"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.ExecContext(ctx, "UPDATE scheduled_tasks SET created_at = datetime('now', '-40 days') WHERE id LIKE '%-old'"); err != nil {
		t.Fatal(err)
	}

	if err = db.Delete(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = db.DeleteOld(ctx, time.Now().AddDate(0, 0, -30).Format("2006-01-02 15:04:05")); err != nil {
		t.Fatal(err)
	}

	var left string
	if err = db.QueryRowContext(ctx, "SELECT group_concat(id) FROM (SELECT id FROM scheduled_tasks ORDER BY id)").Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != "done-new,kept,waiting-old" {
		t.Errorf("left: %s", left)
	}
}

func TestGetPendingScheduled_ComparesAcrossZones(t *testing.T) {
	db, err := NewDB("sqlite", t.TempDir(), "", "../../migrations")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	wib := time.FixedZone("WIB", 7*3600)
	west := time.FixedZone("West", -7*3600)
	now := time.Now()
	for id, at := range map[string]time.Time{
		"due-utc":    now.Add(-time.Minute).UTC(),
		"due-wib":    now.Add(-time.Minute).In(wib),
		"due-west":   now.Add(-time.Minute).In(west),
		"later-utc":  now.Add(time.Hour).UTC(),
		"later-wib":  now.Add(time.Hour).In(wib),
		"later-west": now.Add(time.Hour).In(west),
	} {
		st := domain.ScheduledTask{ID: id, TaskType: "mirror", URL: "https://example.com/a", ScheduledAt: at.Format(time.RFC3339)}
		if err = db.SaveScheduled(ctx, st); err != nil {
			t.Fatal(err)
		}
	}

	tasks, err := db.GetPendingScheduled(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, task := range tasks {
		got = append(got, task.ID)
	}
	slices.Sort(got)
	if want := []string{"due-utc", "due-west", "due-wib"}; !slices.Equal(got, want) {
		t.Fatalf("due schedules = %v, want %v", got, want)
	}
}

func TestBackup_CanBeOpened(t *testing.T) {
	db, tempDir := setupTestDB(t)
	defer func() { _ = os.RemoveAll(tempDir) }()
	defer func() { _ = db.Close() }()
	if err := db.Set(context.Background(), "k", "v"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for i := range keptBackups {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("zee-mirror-2020010%d.db", i+1)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 { // the second call on the same day does nothing
		if err := db.Backup(dir); err != nil {
			t.Fatal(err)
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(files) != keptBackups || filepath.Base(files[0]) != "zee-mirror-20200102.db" {
		t.Fatalf("the oldest backup should be gone: %q", files)
	}

	restored := t.TempDir()
	content, err := os.ReadFile(files[len(files)-1])
	if err != nil {
		t.Fatal(err)
	}
	// #nosec G703 -- both folders belong to the test
	if err = os.WriteFile(filepath.Join(restored, "zee-mirror.db"), content, 0o600); err != nil {
		t.Fatal(err)
	}
	copied, err := NewDB("sqlite", restored, "", "../../migrations")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = copied.Close() }()
	if got, err := copied.Get(context.Background(), "k"); err != nil || got != "v" {
		t.Errorf("restored value = %q, %v", got, err)
	}
}

func TestStats_UseLocalDay(t *testing.T) {
	old := time.Local
	t.Cleanup(func() { time.Local = old })
	time.Local = time.FixedZone("WIB", 7*3600)
	db, tempDir := setupTestDB(t)
	defer func() { _ = os.RemoveAll(tempDir) }()
	defer func() { _ = db.Close() }()

	y, m, d := time.Now().Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, time.Local)
	for id, at := range map[string]time.Time{"today": midnight.Add(time.Minute), "yesterday": midnight.Add(-time.Minute)} {
		if err := db.Save(context.Background(), domain.TaskRecord{ID: id, UserID: 5, Status: "completed", TotalSize: 1, CreatedAt: at.UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	today, err := db.GetTodayStats(context.Background())
	if err != nil || today.TotalTasks != 1 {
		t.Errorf("today = %+v, %v", today, err)
	}
	mine, err := db.GetUserTodayStats(context.Background(), 5)
	if err != nil || mine.TotalTasks != 1 {
		t.Errorf("my day = %+v, %v", mine, err)
	}
	week, err := db.GetWeeklyStats(context.Background())
	if err != nil || week[6].TotalTasks != 1 || week[5].TotalTasks != 1 {
		t.Errorf("week = %+v, %v", week, err)
	}
}

func TestWeeklyAndMonthlyStats_CountToday(t *testing.T) {
	db, tempDir := setupTestDB(t)
	defer func() { _ = os.RemoveAll(tempDir) }()
	defer func() { _ = db.Close() }()
	ctx := context.Background()
	if err := db.Save(ctx, domain.TaskRecord{ID: "s1", Status: "completed", TotalSize: 5, CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	for name, get := range map[string]func(context.Context) ([]DailyStats, error){"weekly": db.GetWeeklyStats, "monthly": db.GetMonthlyStats} {
		stats, err := get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if today := stats[len(stats)-1]; today.CompletedTasks != 1 || today.TotalBandwidth != 5 {
			t.Errorf("%s: today = %+v, want one completed task", name, today)
		}
	}
}
