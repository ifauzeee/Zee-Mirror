package service

import (
	"net/http"
	"strings"
	"time"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

// telegramClient gives calls that move whole files more time than normal calls.
type telegramClient struct {
	normal, files *http.Client
}

func newTelegramClient() telegramClient {
	return telegramClient{
		normal: &http.Client{Timeout: 90 * time.Second},
		files:  &http.Client{Timeout: 3 * time.Hour},
	}
}

func (c telegramClient) Do(req *http.Request) (*http.Response, error) {
	// The local Bot API answers getFile only after it has downloaded the file.
	if strings.HasSuffix(req.URL.Path, "/getFile") || strings.HasPrefix(req.Header.Get("Content-Type"), "multipart/") {
		return c.files.Do(req) // #nosec G704 -- the URL is the configured Bot API
	}
	return c.normal.Do(req) // #nosec G704 -- the URL is the configured Bot API
}

// NewBot connects to Telegram, through telegramAPI if it is set.
func NewBot(token, telegramAPI string) (*tgbotapi.BotAPI, error) {
	if telegramAPI == "" {
		telegramAPI = tgbotapi.APIEndpoint
	}
	return tgbotapi.NewBotAPIWithOptions(token, tgbotapi.WithAPIEndpoint(telegramAPI), tgbotapi.WithHTTPClient(newTelegramClient()))
}
