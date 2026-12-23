package media

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/repository"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"

	"zee-mirror/internal/config"
	"zee-mirror/internal/service"
)

type noUsers struct{ repository.FullRepository }

func (noUsers) GetByID(context.Context, int64) (*domain.User, error) {
	return nil, errors.New("no user")
}

func TestMediaCommands_IgnoreServerPaths(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		t.Errorf("ran %s %q", name, args)
		return exec.CommandContext(ctx, "false")
	}
	replies := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("text") != "" {
			replies++
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"message_id":1,"chat":{"id":1}}}`))
	}))
	defer srv.Close()
	bot, err := tgbotapi.NewBotAPIWithOptions("1:x", tgbotapi.WithAPIEndpoint(srv.URL+"/bot%s/%s"), tgbotapi.WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{OwnerID: 1}
	s := &service.BotService{DB: noUsers{}, Config: cfg, Bot: bot, Auth: service.NewAuthService(cfg, nil, nil)}
	message := &tgbotapi.Message{From: &tgbotapi.User{ID: 1}}

	handlers := map[string]func(*service.BotService, *tgbotapi.Message, string){
		"/app/config/x.mp4":     HandleExtractAudio,
		"/app/x.mp4 low":        HandleCompressVideo,
		"/app/x.mp4 00:01":      HandleGenerateThumbnail,
		"/app/x.mp4 /app/a.srt": HandleEmbedSubtitle,
		"/app/x.mp4 a.srt":      HandleHardsub,
		"mkv":                   HandleConvertFormat,
		"/app/config":           HandleMediaInfo,
		"/app/x.mp4 4":          HandleScreenshots,
		"720p":                  HandleRescale,
	}
	for args, handle := range handlers {
		handle(s, message, args)
	}
	if replies != len(handlers) {
		t.Errorf("%d usage replies, want %d", replies, len(handlers))
	}
}

func TestScaleFor(t *testing.T) {
	for in, want := range map[string]string{
		"720p": "1280:720", "4K": "3840:2160", "640x360": "640:360", "640:360": "640:360",
		"": "", "big": "", "1x/../../etc/x": "", "640x360,drawtext=x": "",
	} {
		if got := scaleFor(in); got != want {
			t.Errorf("scaleFor(%q) = %q, want %q", in, got, want)
		}
	}
}
