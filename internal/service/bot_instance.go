package service

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type BotInstance struct {
	Bot   *tgbotapi.BotAPI
	Token string
	Alias string
}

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

func InitBots(tokens []string, telegramAPI string) ([]*BotInstance, error) {
	var instances []*BotInstance

	httpClient := newTelegramClient()

	for i, token := range tokens {
		token := token
		alias := fmt.Sprintf("bot%d", i+1)

		var bot *tgbotapi.BotAPI
		var err error

		if telegramAPI != "" {
			bot, err = tgbotapi.NewBotAPIWithAPIEndpoint(token, telegramAPI)
		} else {
			bot, err = tgbotapi.NewBotAPI(token)
		}

		if err != nil {
			slog.Error("Failed to initialize bot", "index", i, "error", err)
			continue
		}

		bot.Client = httpClient
		bot.Debug = false

		instances = append(instances, &BotInstance{
			Bot:   bot,
			Token: maskToken(token),
			Alias: alias,
		})

		slog.Info("Bot initialized", "alias", alias, "username", bot.Self.UserName)
	}

	return instances, nil
}

func maskToken(token string) string {
	if len(token) <= 8 {
		return "****"
	}
	return token[:4] + "..." + token[len(token)-4:]
}
