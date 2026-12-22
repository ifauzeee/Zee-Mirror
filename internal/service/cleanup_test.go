package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"zee-mirror/internal/config"
)

func TestIsTaskDirName(t *testing.T) {
	for name, want := range map[string]bool{
		"1a2b3c4d-5e6":        true, // uuid[:12] task id
		"1a2b3c4d-5e6_3":      true, // playlist sub-task
		"batch_20260101_1200": true,
		"batch_abc_output":    true,
		"movies":              false,
		"my-upload.zip":       false,
		"12345678":            false, // old 8-char guess, not a real id
		"tqueue":              false,
	} {
		if got := IsTaskDirName(name); got != want {
			t.Errorf("IsTaskDirName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestPerformDiskCleanup_OnlyRemovesOldTaskDirs(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	mk := func(name string, isDir bool) string {
		p := filepath.Join(dir, name)
		if isDir {
			if err := os.Mkdir(p, 0o750); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
		return p
	}
	oldTask := mk("1a2b3c4d-5e6", true)
	upload := mk("my-upload.zip", false)
	userDir := mk("movies", true)

	s := &BotService{
		Config:      &config.Config{DownloadDir: dir},
		TaskManager: &TaskManager{Tasks: map[string]*Task{}},
	}
	s.performDiskCleanup()

	if _, err := os.Stat(oldTask); !os.IsNotExist(err) {
		t.Error("old task folder should be removed")
	}
	for _, p := range []string{upload, userDir} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s is not a task folder and must be kept: %v", p, err)
		}
	}
}
