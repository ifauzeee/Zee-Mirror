package file

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zee-mirror/internal/config"
	"zee-mirror/internal/service"
)

func TestParseMoveArgs(t *testing.T) {
	for args, want := range map[string][2]string{
		"a.zip b.zip":             {"a.zip", "b.zip"},
		"a.zip Backup/":           {"a.zip", "Backup/a.zip"},
		"my film.mp4 | old/a.mp4": {"my film.mp4", "old/a.mp4"},
		`"my film.mp4" "new.mp4"`: {"my film.mp4", "new.mp4"},
		"“my film.mp4” new.mp4":   {"my film.mp4", "new.mp4"},
	} {
		if src, dst, ok := parseMoveArgs(args); !ok || src != want[0] || dst != want[1] {
			t.Errorf("parseMoveArgs(%q) = %q, %q, %v", args, src, dst, ok)
		}
	}
	for _, args := range []string{"", "a.zip", "| b", "/ b", `"a b"`} {
		if src, dst, ok := parseMoveArgs(args); ok {
			t.Errorf("parseMoveArgs(%q) accepted %q, %q", args, src, dst)
		}
	}
}

func TestDeletePath_NeverTheWholeFolder(t *testing.T) {
	s := &service.BotService{Config: &config.Config{RcloneDest: "gdrive:/Bot/"}}
	if got, ok := deletePath(s, "/a b/c.zip"); !ok || got != "gdrive:/Bot/a b/c.zip" {
		t.Errorf("deletePath = %q, %v", got, ok)
	}
	for _, name := range []string{"", "/", ".", "./", "//", "a/..", `\`} {
		if got, ok := deletePath(s, name); ok {
			t.Errorf("deletePath(%q) allowed %q", name, got)
		}
	}
}

func TestStatDrive(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$3\" in *dir) echo '{\"Name\":\"dir\",\"IsDir\":true}';; *) echo 'directory not found' >&2; exit 3;; esac\n"
	if err := os.WriteFile(filepath.Join(bin, "rclone"), []byte(script), 0o755); err != nil { // #nosec G306 -- must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	s := &service.BotService{TaskManager: &service.TaskManager{}}
	if file, err := statDrive(context.Background(), s, "gdrive:/dir"); err != nil || !file.IsDir {
		t.Errorf("folder = %+v, %v", file, err)
	}
	if _, err := statDrive(context.Background(), s, "gdrive:/gone"); err == nil {
		t.Error("a missing file must be an error, or /rm would go on")
	}
}

func TestDriveList_Pages(t *testing.T) {
	files := make([]service.DriveFile, 45)
	for i := range files {
		files[i].Name = strings.Repeat("n", 200)
	}
	for page, want := range map[int]int{-1: 20, 0: 20, 1: 20, 2: 5, 9: 5} {
		if got := len(drivePage(files, page)); got != want {
			t.Errorf("page %d has %d entries, want %d", page, got, want)
		}
	}
	text := formatDriveFileList("id", "/", files, 2)
	if !strings.Contains(text, "Halaman `3/3`") || !strings.Contains(text, "File: `45`") {
		t.Error(text)
	}
	if text = formatDriveFileList("id", "/", files, 0); len(text) > 4096 {
		t.Errorf("message has %d bytes", len(text))
	}
	s := &service.BotService{}
	kb := buildDriveNavigationKeyboard(s, "id", files, "docs", 1)
	pager := kb.InlineKeyboard[len(kb.InlineKeyboard)-2]
	if len(pager) != 2 || !strings.HasPrefix(*pager[0].CallbackData, "dr:p:0:id:") || !strings.HasPrefix(*pager[1].CallbackData, "dr:p:2:id:") {
		t.Errorf("pager = %+v", pager)
	}
}
