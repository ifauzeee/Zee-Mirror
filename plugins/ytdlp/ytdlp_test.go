package ytdlp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"zee-mirror/internal/domain"
)

func TestGetPlaylistMetadata_PassesURL(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	var got []string
	execCommand = func(ctx context.Context, _ string, args ...string) *exec.Cmd {
		got = args
		return exec.CommandContext(ctx, "echo", `{"title":"t"}`)
	}
	if _, err := (&Engine{ConfigDir: t.TempDir()}).GetPlaylistMetadata(context.Background(), "https://x/list"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got[len(got)-2:], []string{"--", "https://x/list"}) {
		t.Errorf("url is not the last argument: %q", got)
	}
}

func TestBurnSubtitles_UsesTheFirstWantedLanguage(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	dir := t.TempDir()
	var used string
	execCommand = func(ctx context.Context, _ string, args ...string) *exec.Cmd {
		content, _ := os.ReadFile(filepath.Join(dir, "sub.srt"))
		used = string(content)
		return exec.CommandContext(ctx, "touch", args[len(args)-1])
	}
	for _, name := range []string{"it's a [film].mp4", "it's a [film].en.srt", "it's a [film].id.srt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := (&Engine{}).burnSubtitles(context.Background(), dir, "fr, id,en"); err != nil {
		t.Fatal(err)
	}
	if used != "it's a [film].id.srt" {
		t.Errorf("burned %q, want the Indonesian subtitle", used)
	}
}

func TestBuildYTDLPArgs_QualityFromSettings(t *testing.T) {
	args := (&Engine{ConfigDir: t.TempDir()}).buildYTDLPArgs(&domain.Task{Quality: "1080p"}, "out")
	if !slices.Contains(args, "bestvideo[height<=?1080]+bestaudio/best[height<=?1080]/best[height<=?1080]") {
		t.Errorf("height is not a number: %q", args)
	}
}
