package basic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.log")
	if err := os.WriteFile(path, []byte(strings.Repeat("an old line\n", 1000)+"one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := logTail(path, 2); err != nil || got != "one\ntwo" {
		t.Errorf("got %q, %v", got, err)
	}
	got, err := logTail(path, 5000)
	if err != nil || len(got) > 3900 || !strings.HasPrefix(got, "an old line\n") || !strings.HasSuffix(got, "\ntwo") {
		t.Errorf("got %d characters starting with %q, %v", len(got), got[:20], err)
	}
}
