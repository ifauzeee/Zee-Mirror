package search

import (
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
	"github.com/google/uuid"
)

type Result struct {
	Title   string
	Size    string
	Seeders string
	Magnet  string
	Source  string
}

type Session struct {
	CreatedAt time.Time
	Query     string
	Provider  string
	Results   []Result
	Page      int
}

var (
	SearchSessions = make(map[string]*Session)
	SearchMu       sync.RWMutex
)

const (
	searchSessionCleanupInterval = 30 * time.Minute
	searchSessionMaxAge          = 1 * time.Hour
)

func StartSearchSessionCleanup(shutdown <-chan struct{}) {
	ticker := time.NewTicker(searchSessionCleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-shutdown:
			return
		case <-ticker.C:
			cleanupSearchSessions()
		}
	}
}

func cleanupSearchSessions() {
	cutoff := time.Now().Add(-searchSessionMaxAge)

	SearchMu.Lock()
	var toRemove []string
	for id, session := range SearchSessions {
		if session.CreatedAt.Before(cutoff) {
			toRemove = append(toRemove, id)
		}
	}
	for _, id := range toRemove {
		delete(SearchSessions, id)
	}
	SearchMu.Unlock()

	if len(toRemove) > 0 {
		slog.Debug("Search session cleanup completed", "removed", len(toRemove))
	}
}

func HandleSearch(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAuthorized(message.From.ID) {
		return
	}

	if args == "" {
		s.Reply(message, i18n.Pick(lang, "⚠️ *Format Salah*\n\nGunakan: `/search <kata kunci>` atau `/searchall <kata kunci>`", "⚠️ *Wrong Format*\n\nUsage: `/search <keyword>` or `/searchall <keyword>`"))
		return
	}

	sessionID := uuid.New().String()[:12]
	SearchMu.Lock()
	SearchSessions[sessionID] = &Session{CreatedAt: time.Now(), Query: args}
	SearchMu.Unlock()

	if message.Command() != "searchall" {
		s.SendOrEditMessage(message.Chat.ID, 0, providerText(lang, args), providerKeyboard(lang, sessionID))
		return
	}

	sent, err := s.Send(tgbotapi.NewMessage(message.Chat.ID, fmt.Sprintf(i18n.Pick(lang, "🔍 Mencari %s di semua sumber...", "🔍 Searching all sources for %s..."), args)))
	if err != nil {
		slog.Error("Failed to send initial search message", "error", err)
		return
	}
	go runSearch(s, lang, sent.Chat.ID, sent.MessageID, sessionID, args, allProviders)
}

func providerText(lang, query string) string {
	return fmt.Sprintf(i18n.Pick(lang, "🔍 *Pencarian:* `%s`\n\nPilih sumber torrent:", "🔍 *Search:* `%s`\n\nChoose a torrent source:"), utils.EscapeMarkdownV2Code(query))
}

func providerKeyboard(lang, sessionID string) tgbotapi.InlineKeyboardMarkup {
	button := tgbotapi.NewInlineKeyboardButtonData
	var row []tgbotapi.InlineKeyboardButton
	for _, p := range providers {
		row = append(row, button(p.label, "t_search:"+p.key+":"+sessionID))
	}
	return tgbotapi.NewInlineKeyboardMarkup(row, tgbotapi.NewInlineKeyboardRow(
		button(i18n.Pick(lang, "Semua sumber", "All sources"), "t_search:"+allProviders+":"+sessionID), button(i18n.Pick(lang, "Tutup", "Close"), "t_close:"+sessionID)))
}

func runSearch(s *service.BotService, lang string, chatID int64, messageID int, sessionID, query, key string) {
	slog.Info("Torrent search initiated", "provider", key)
	results := searchProviders(key, query)

	label := i18n.Pick(lang, "Semua", "All")
	for _, p := range providers {
		if p.key == key {
			label = p.label
		}
	}
	SearchMu.Lock()
	if session, ok := SearchSessions[sessionID]; ok {
		session.Results, session.Provider, session.Page = results, label, 0
	}
	SearchMu.Unlock()

	showSearchResults(s, lang, chatID, messageID, sessionID)
}

func HandleSearchCallback(s *service.BotService, callback *tgbotapi.CallbackQuery, parts []string) {
	lang := s.GetUserLanguage(callback.From.ID)
	if len(parts) < 3 {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "❌ Pencarian tidak valid", "❌ Invalid search")))
		return
	}
	key, sessionID := parts[1], parts[2]

	SearchMu.RLock()
	session, exists := SearchSessions[sessionID]
	query := ""
	if exists {
		query = session.Query
	}
	SearchMu.RUnlock()
	if !exists {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "❌ Sesi berakhir", "❌ This session has ended")))
		return
	}

	_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "🔍 Mencari...", "🔍 Searching...")))
	s.EditMessage(callback.Message.Chat.ID, callback.Message.MessageID, fmt.Sprintf(i18n.Pick(lang, "🔍 Mencari `%s`", "🔍 Searching for `%s`"), utils.EscapeMarkdownV2Code(query)))
	runSearch(s, lang, callback.Message.Chat.ID, callback.Message.MessageID, sessionID, query, key)
}

const resultsPerPage = 5

func showSearchResults(s *service.BotService, lang string, chatID int64, messageID int, sessionID string) {
	SearchMu.Lock()
	session, exists := SearchSessions[sessionID]
	if !exists {
		SearchMu.Unlock()
		s.SendOrEditMessage(chatID, messageID, i18n.Pick(lang, "❌ Sesi pencarian telah berakhir\\. Silakan cari ulang\\.", "❌ This search has expired\\. Please search again\\."), nil)
		return
	}
	pages := max(1, (len(session.Results)+resultsPerPage-1)/resultsPerPage)
	session.Page = max(0, min(session.Page, pages-1))
	page, provider, query := session.Page, session.Provider, session.Query
	start := page * resultsPerPage
	items := slices.Clone(session.Results[start:min(start+resultsPerPage, len(session.Results))])
	SearchMu.Unlock()

	if len(items) == 0 {
		s.SendOrEditMessage(chatID, messageID, fmt.Sprintf(i18n.Pick(lang, "📭 *Tidak ada hasil untuk* `%s` *\\(%s\\)*\n\nCoba kata kunci atau sumber lain:", "📭 *No results for* `%s` *\\(%s\\)*\n\nTry another keyword or source:"),
			utils.EscapeMarkdownV2Code(query), utils.EscapeMarkdownV2(provider)), providerKeyboard(lang, sessionID))
		return
	}

	var text strings.Builder
	fmt.Fprintf(&text, i18n.Pick(lang, "🔍 *Hasil Pencarian \\(%s\\)*\n`%s`\n\n📄 Halaman %d/%d\n\n", "🔍 *Search Results \\(%s\\)*\n`%s`\n\n📄 Page %d/%d\n\n"),
		utils.EscapeMarkdownV2(provider), utils.EscapeMarkdownV2Code(query), page+1, pages)

	button := tgbotapi.NewInlineKeyboardButtonData
	var numbers, nav []tgbotapi.InlineKeyboardButton
	for i, item := range items {
		fmt.Fprintf(&text, "%d\\. *%s*\n📦 %s • 👤 %s • 🌐 %s\n\n",
			start+i+1,
			utils.EscapeMarkdownV2(utils.TruncateString(item.Title, 40)),
			utils.EscapeMarkdownV2(item.Size),
			utils.EscapeMarkdownV2(item.Seeders),
			utils.EscapeMarkdownV2(item.Source),
		)
		numbers = append(numbers, button(strconv.Itoa(start+i+1), fmt.Sprintf("t_item:%d:%s", start+i, sessionID)))
	}
	if page > 0 {
		nav = append(nav, button(i18n.Pick(lang, "Sebelumnya", "Previous"), fmt.Sprintf("t_page:%d:%s", page-1, sessionID)))
	}
	if page < pages-1 {
		nav = append(nav, button(i18n.Pick(lang, "Berikutnya", "Next"), fmt.Sprintf("t_page:%d:%s", page+1, sessionID)))
	}
	rows := [][]tgbotapi.InlineKeyboardButton{numbers}
	if len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(button(i18n.Pick(lang, "Ganti sumber", "Change source"), "t_back:"+sessionID), button(i18n.Pick(lang, "Tutup", "Close"), "t_close:"+sessionID)))
	s.SendOrEditMessage(chatID, messageID, text.String(), tgbotapi.NewInlineKeyboardMarkup(rows...))
}

func HandleSearchNavCallback(s *service.BotService, callback *tgbotapi.CallbackQuery, parts []string) {
	lang := s.GetUserLanguage(callback.From.ID)
	answer := ""
	defer func() { _, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, answer)) }()
	if len(parts) < 2 {
		return
	}
	action, sessionID := parts[0], parts[len(parts)-1]
	number, _ := strconv.Atoi(parts[1])
	chatID, messageID := callback.Message.Chat.ID, callback.Message.MessageID

	SearchMu.Lock()
	session, exists := SearchSessions[sessionID]
	var query string
	var item Result
	page, found := 0, false
	if exists {
		switch action {
		case "t_page":
			session.Page = number
		case "t_close":
			delete(SearchSessions, sessionID)
		case "t_item":
			if found = number >= 0 && number < len(session.Results); found {
				item = session.Results[number]
			}
		}
		query, page = session.Query, session.Page
	}
	SearchMu.Unlock()

	switch {
	case action == "t_close":
		_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(chatID, messageID))
	case !exists:
		answer = i18n.Pick(lang, "❌ Sesi berakhir, silakan cari ulang", "❌ This session has ended, please search again")
	case action == "t_back":
		s.SendOrEditMessage(chatID, messageID, providerText(lang, query), providerKeyboard(lang, sessionID))
	case action == "t_page":
		showSearchResults(s, lang, chatID, messageID, sessionID)
	case found:
		text := fmt.Sprintf(i18n.Pick(lang, "📄 *Detail Torrent*\n\n", "📄 *Torrent Details*\n\n")+
			i18n.Pick(lang, "*Judul:* `%s`\n", "*Title:* `%s`\n")+
			i18n.Pick(lang, "*Ukuran:* `%s`\n", "*Size:* `%s`\n")+
			"*Seeders:* `%s`\n"+
			i18n.Pick(lang, "*Sumber:* `%s`\n\n", "*Source:* `%s`\n\n")+
			i18n.Pick(lang, "🧲 *Link Magnet:*\n`%s`\n\n", "🧲 *Magnet Link:*\n`%s`\n\n")+
			i18n.Pick(lang, "Salin link di atas, atau balas pesan ini dengan /mirror", "Copy the link above, or reply to this message with /mirror"),
			utils.EscapeMarkdownV2Code(item.Title),
			utils.EscapeMarkdownV2Code(item.Size),
			utils.EscapeMarkdownV2Code(item.Seeders),
			utils.EscapeMarkdownV2Code(item.Source),
			utils.EscapeMarkdownV2Code(CleanMagnetLink(item.Magnet)),
		)
		s.SendOrEditMessage(chatID, messageID, text, tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Kembali", "Back"), fmt.Sprintf("t_page:%d:%s", page, sessionID)),
			tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Tutup", "Close"), "t_close:"+sessionID))))
	}
}
