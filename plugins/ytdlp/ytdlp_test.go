package ytdlp

import (
	"context"
	"os/exec"
	"slices"
	"testing"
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
