package main

import (
	"errors"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zee-mirror/internal/config"
)

func TestLogger_HidesBotToken(t *testing.T) {
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })
	dir := t.TempDir()
	setupLogger(&config.Config{ConfigDir: dir})

	token := "123456789:" + strings.Repeat("a", 35)
	slog.Error("failed bot"+token, "error", errors.New("Post https://api.telegram.org/bot"+token+"/getMe: EOF"), "path", "/x/"+token+"/f")
	log.Println("library error", token)

	out, err := os.ReadFile(filepath.Join(dir, "zee-mirror.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), token) || strings.Count(string(out), "<token>") != 4 {
		t.Errorf("token not hidden:\n%s", out)
	}
}
