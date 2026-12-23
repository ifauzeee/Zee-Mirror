package torrent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/internal/downloader"
)

func TestDownload_FailsWhenAria2StopsAnswering(t *testing.T) {
	old := aria2PollInterval
	t.Cleanup(func() { aria2PollInterval = old })
	aria2PollInterval = time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req RPCRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Method == "aria2.tellStatus" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(RPCResponse{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"gid1"`)})
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := NewAria2Engine(t.TempDir(), srv.URL, "").Download(ctx, &domain.Task{URL: "https://example.com/a"}, t.TempDir(), func(downloader.ProgressUpdate) {})
	if err == nil || ctx.Err() != nil {
		t.Fatalf("download should fail by itself, got %v", err)
	}
}
