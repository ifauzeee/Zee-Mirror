package service

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// taskDirRe matches task IDs ("1a2b3c4d5e6f", before "1a2b3c4d-5e6") and playlist sub-task
// IDs ("<id>_<n>"), which are also their folder names under DownloadDir. Files for media commands and
// torrents sent to the bot are in "media_<id>".
var taskDirRe = regexp.MustCompile(`^(media_)?[0-9a-f]{8}(-[0-9a-f]{3}|[0-9a-f]{4})(_\d+)?$`)

// IsTaskDirName reports whether a top-level DownloadDir entry was created by a task
// or batch. Anything else (dashboard uploads, Bot API data) is not ours to delete.
func IsTaskDirName(name string) bool {
	return taskDirRe.MatchString(name) || strings.HasPrefix(name, "batch_")
}

func (s *BotService) startDiskCleanupWorker() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-s.TaskManager.ShutdownChan:
			return
		case <-ticker.C:
			s.performDiskCleanup()
		}
	}
}

func (s *BotService) performDiskCleanup() {
	cutoff := time.Now().Add(-24 * time.Hour)

	entries, err := os.ReadDir(s.Config.DownloadDir)
	if err != nil {
		slog.Error("Error reading download dir", "error", err, "path", s.Config.DownloadDir)
		return
	}

	for _, entry := range entries {
		if !entry.IsDir() || !IsTaskDirName(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}

		if info.ModTime().Before(cutoff) {
			path := filepath.Join(s.Config.DownloadDir, entry.Name())

			if s.TaskManager.GetTask(entry.Name()) != nil || s.usedByTask(entry.Name()) {
				continue
			}

			slog.Info("Removing old entry", "name", entry.Name())
			_ = os.RemoveAll(path)
		}
	}

	if usage := s.GetDiskUsage(); usage > 90 {
		slog.Warn("Disk usage critical", "usage", usage)
	}
}

// usedByTask reports whether a waiting or running task still reads from this folder.
func (s *BotService) usedByTask(folder string) bool {
	return slices.ContainsFunc(s.TaskManager.GetActiveTasks(), func(t *Task) (used bool) {
		t.Read(func() { used = strings.Contains(filepath.ToSlash(t.URL), "/"+folder+"/") })
		return used
	})
}

func (s *BotService) GetDiskUsage() float64 {
	return s.getDiskUsageOS()
}

func (s *BotService) startDatabaseCleanupWorker() {
	if s.Config.AutoCleanupDays <= 0 {
		slog.Info("Database auto-cleanup is disabled (AUTO_CLEANUP_DAYS <= 0)")
		return
	}

	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()

	slog.Info("Database auto-cleanup worker started", "days", s.Config.AutoCleanupDays)

	s.performDatabaseCleanup()

	for {
		select {
		case <-s.TaskManager.ShutdownChan:
			return
		case <-ticker.C:
			s.performDatabaseCleanup()
		}
	}
}

func (s *BotService) performDatabaseCleanup() {
	ctx := context.Background()
	threshold := time.Now().AddDate(0, 0, -s.Config.AutoCleanupDays).Format("2006-01-02 15:04:05")

	deleted, err := s.DB.DeleteOld(ctx, threshold)
	if err != nil {
		slog.Error("Failed to perform database auto-cleanup", "error", err)
		return
	}

	if deleted > 0 {
		slog.Info("Database auto-cleanup completed", "deleted_tasks", deleted, "older_than_days", s.Config.AutoCleanupDays)
	}
}
