package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/pkg/netguard"

	"github.com/stretchr/testify/require"
)

func TestLocalFile_FailsWhenItStopsGrowing(t *testing.T) {
	old := localFileStall
	t.Cleanup(func() { localFileStall = old })
	localFileStall = 10 * time.Millisecond
	s, _ := newBatchService(t, fakeEngine{})
	source := filepath.Join(t.TempDir(), "part.bin")
	require.NoError(t, os.WriteFile(source, []byte("half"), 0o600))
	task := &Task{Task: domain.Task{ID: "a", TotalSize: 100, Ctx: context.Background()}, DB: s.DB}
	s.HandleLocalFileDownload(task, source, t.TempDir())
	require.Equal(t, StatusFailed, task.Status)
	require.Contains(t, task.Error, "stopped growing")
	require.FileExists(t, source, "the file belongs to the Bot API")
}

func TestInstallCookies(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "in.txt"), filepath.Join(dir, "cookies.txt")
	for content, ok := range map[string]bool{
		"# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tTRUE\t0\tname\tvalue\n": true,
		`[{"name":"a"}]`: false,
		"\t" + strings.Repeat("a", maxCookiesFile): false,
	} {
		_ = os.Remove(dst)
		require.NoError(t, os.WriteFile(src, []byte(content), 0o600))
		err := installCookies(src, dst)
		require.Equal(t, ok, err == nil, "%.20q: %v", content, err)
		if ok {
			require.FileExists(t, dst)
		} else {
			require.NoFileExists(t, dst)
		}
	}
}

func TestDownloadTorrentFile_Limits(t *testing.T) {
	size, status := 10, http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write(make([]byte, size))
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "a.torrent")

	require.Error(t, downloadTorrentFile(srv.URL, path), "private addresses are blocked")

	old := netguard.Blocked
	t.Cleanup(func() { netguard.Blocked = old })
	netguard.Blocked = func(netip.Addr) bool { return false }
	require.NoError(t, downloadTorrentFile(srv.URL, path))
	require.NoError(t, os.Remove(path))
	size = maxTorrentFile + 1
	require.Error(t, downloadTorrentFile(srv.URL, path))
	size, status = 10, http.StatusNotFound
	require.Error(t, downloadTorrentFile(srv.URL, path))
	require.NoFileExists(t, path)
}
