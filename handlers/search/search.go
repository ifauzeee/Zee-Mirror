package search

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"zee-mirror/internal/service"
	"zee-mirror/pkg/utils"

	"github.com/PuerkitoBio/goquery"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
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
	if !s.IsAuthorized(message.From.ID) {
		return
	}

	if args == "" {
		s.Reply(message, "⚠️ *Format Salah*\n\nGunakan: `/search <query>` atau `/searchall <query>`")
		return
	}

	sessionID := uuid.New().String()[:12]
	SearchMu.Lock()
	SearchSessions[sessionID] = &Session{CreatedAt: time.Now(), Query: args}
	SearchMu.Unlock()

	if message.Command() != "searchall" {
		s.SendOrEditMessage(message.Chat.ID, 0, providerText(args), providerKeyboard(sessionID))
		return
	}

	sent, err := s.Send(tgbotapi.NewMessage(message.Chat.ID, fmt.Sprintf("🔍 Mencari %s di semua sumber...", args)))
	if err != nil {
		slog.Error("Failed to send initial search message", "error", err)
		return
	}
	go runSearch(s, sent.Chat.ID, sent.MessageID, sessionID, args, allProviders)
}

const allProviders = "all"

type provider struct {
	search     func(query string) []Result
	key, label string
}

var providers = []provider{
	{searchSolidTorrents, "solid", "SolidTorrents"},
	{scrapeNyaa, "nyaa", "Nyaa"},
	{searchPirateBay, "apibay", "PirateBay"},
}

func providerText(query string) string {
	return fmt.Sprintf("🔍 *Pencarian:* `%s`\n\nPilih provider torrent untuk mulai mencari:", utils.EscapeMarkdownV2Code(query))
}

func providerKeyboard(sessionID string) tgbotapi.InlineKeyboardMarkup {
	button := tgbotapi.NewInlineKeyboardButtonData
	var row []tgbotapi.InlineKeyboardButton
	for _, p := range providers {
		row = append(row, button(p.label, "t_search:"+p.key+":"+sessionID))
	}
	return tgbotapi.NewInlineKeyboardMarkup(row, tgbotapi.NewInlineKeyboardRow(
		button("Semua sumber", "t_search:"+allProviders+":"+sessionID), button("Tutup", "t_close:"+sessionID)))
}

// searchProviders asks one source, or all of them at the same time.
func searchProviders(key, query string) []Result {
	found := make([][]Result, len(providers))
	var wg sync.WaitGroup
	for i, p := range providers {
		if key == p.key || key == allProviders {
			wg.Go(func() { found[i] = p.search(query) })
		}
	}
	wg.Wait()

	results := slices.Concat(found...)
	SortResultsBySeeders(results)
	return results
}

func runSearch(s *service.BotService, chatID int64, messageID int, sessionID, query, key string) {
	slog.Info("Torrent search initiated", "provider", key)
	results := searchProviders(key, query)

	label := "Semua"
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

	showSearchResults(s, chatID, messageID, sessionID)
}

func SortResultsBySeeders(results []Result) {
	sort.Slice(results, func(i, j int) bool {
		s1 := parseSeeders(results[i].Seeders)
		s2 := parseSeeders(results[j].Seeders)
		return s1 > s2
	})
}

func parseSeeders(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	val, _ := strconv.Atoi(s)
	return val
}

func HandleSearchCallback(s *service.BotService, callback *tgbotapi.CallbackQuery, parts []string) {
	if len(parts) < 3 {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, "❌ Query tidak valid"))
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
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, "❌ Sesi berakhir"))
		return
	}

	_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, "🔍 Mencari..."))
	s.EditMessage(callback.Message.Chat.ID, callback.Message.MessageID, fmt.Sprintf("🔍 Mencari `%s`", utils.EscapeMarkdownV2Code(query)))
	runSearch(s, callback.Message.Chat.ID, callback.Message.MessageID, sessionID, query, key)
}

const resultsPerPage = 5

func showSearchResults(s *service.BotService, chatID int64, messageID int, sessionID string) {
	SearchMu.Lock()
	session, exists := SearchSessions[sessionID]
	if !exists {
		SearchMu.Unlock()
		s.SendOrEditMessage(chatID, messageID, "❌ Sesi pencarian telah berakhir\\. Silakan cari ulang\\.", nil)
		return
	}
	pages := max(1, (len(session.Results)+resultsPerPage-1)/resultsPerPage)
	session.Page = max(0, min(session.Page, pages-1))
	page, provider, query := session.Page, session.Provider, session.Query
	start := page * resultsPerPage
	items := slices.Clone(session.Results[start:min(start+resultsPerPage, len(session.Results))])
	SearchMu.Unlock()

	if len(items) == 0 {
		s.SendOrEditMessage(chatID, messageID, fmt.Sprintf("📭 *Tidak ada hasil untuk* `%s` *\\(%s\\)*\n\nCoba kata kunci atau sumber lain:",
			utils.EscapeMarkdownV2Code(query), utils.EscapeMarkdownV2(provider)), providerKeyboard(sessionID))
		return
	}

	var text strings.Builder
	fmt.Fprintf(&text, "🔍 *Hasil Pencarian \\(%s\\)*\n`%s`\n\n📄 Halaman %d/%d\n\n",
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
		nav = append(nav, button("Sebelumnya", fmt.Sprintf("t_page:%d:%s", page-1, sessionID)))
	}
	if page < pages-1 {
		nav = append(nav, button("Berikutnya", fmt.Sprintf("t_page:%d:%s", page+1, sessionID)))
	}
	rows := [][]tgbotapi.InlineKeyboardButton{numbers}
	if len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(button("Ganti sumber", "t_back:"+sessionID), button("Tutup", "t_close:"+sessionID)))
	s.SendOrEditMessage(chatID, messageID, text.String(), tgbotapi.NewInlineKeyboardMarkup(rows...))
}

func HandleSearchNavCallback(s *service.BotService, callback *tgbotapi.CallbackQuery, parts []string) {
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
		answer = "❌ Sesi berakhir, silakan cari ulang"
	case action == "t_back":
		s.SendOrEditMessage(chatID, messageID, providerText(query), providerKeyboard(sessionID))
	case action == "t_page":
		showSearchResults(s, chatID, messageID, sessionID)
	case found:
		text := fmt.Sprintf("📄 *Detail Torrent*\n\n"+
			"*Judul:* `%s`\n"+
			"*Size:* `%s`\n"+
			"*Seeders:* `%s`\n"+
			"*Source:* `%s`\n\n"+
			"🧲 *Magnet Link:*\n`%s`\n\n"+
			"Salin link di atas, atau balas pesan ini dengan /mirror",
			utils.EscapeMarkdownV2Code(item.Title),
			utils.EscapeMarkdownV2Code(item.Size),
			utils.EscapeMarkdownV2Code(item.Seeders),
			utils.EscapeMarkdownV2Code(item.Source),
			utils.EscapeMarkdownV2Code(CleanMagnetLink(item.Magnet)),
		)
		s.SendOrEditMessage(chatID, messageID, text, tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Kembali", fmt.Sprintf("t_page:%d:%s", page, sessionID)),
			tgbotapi.NewInlineKeyboardButtonData("Tutup", "t_close:"+sessionID))))
	}
}

// maxResponse limits what a search site can make the bot read.
const maxResponse = 5 << 20

func searchSolidTorrents(query string) []Result {
	var results []Result
	apiURL := fmt.Sprintf("https://solidtorrents.to/api/v1/search?q=%s&sort=seeders", url.QueryEscape(query))
	slog.Debug("Requesting SolidTorrents", "url", apiURL)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(apiURL)
	if err != nil {
		slog.Error("SolidTorrents request failed", "error", err)
		return results
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			slog.Warn("Error closing SolidTorrents response body", "error", err)
		}
	}()

	slog.Debug("SolidTorrents response", "status", resp.StatusCode)

	if resp.StatusCode != http.StatusOK {
		return results
	}

	var data struct {
		Results []struct {
			Title    string `json:"title"`
			Magnet   string `json:"magnet"`
			InfoHash string `json:"infohash"`
			Size     int64  `json:"size"`
			Seeders  int    `json:"seeders"`
		} `json:"results"`
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(&data); err != nil {
		slog.Error("SolidTorrents decode error", "error", err)
		return results
	}

	seen := make(map[string]bool)

	for _, item := range data.Results {
		if item.Size < 10*1024*1024 {
			continue
		}

		cleanTitle := strings.ReplaceAll(item.Title, ".", " ")
		cleanTitle = strings.TrimSpace(cleanTitle)

		if seen[cleanTitle] {
			continue
		}
		seen[cleanTitle] = true

		magnet := item.Magnet
		if magnet == "" && item.InfoHash != "" {
			magnet = fmt.Sprintf("magnet:?xt=urn:btih:%s&dn=%s", item.InfoHash, url.QueryEscape(item.Title))
		}

		results = append(results, Result{
			Title:   cleanTitle,
			Size:    utils.FormatBytes(item.Size),
			Seeders: fmt.Sprintf("%d", item.Seeders),
			Magnet:  magnet,
			Source:  "Solid",
		})
	}
	return results
}

func scrapeNyaa(query string) []Result {
	var results []Result
	searchURL := fmt.Sprintf("https://nyaa.si/?f=0&c=0_0&q=%s", url.QueryEscape(query))
	slog.Debug("Requesting Nyaa", "url", searchURL)

	client := &http.Client{Timeout: 10 * time.Second}
	req, _ := http.NewRequest("GET", searchURL, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/121.0.0.0 Safari/537.36")

	resp, err := client.Do(req)
	if err != nil {
		slog.Error("Nyaa request failed", "error", err)
		return results
	}
	defer func() {
		if errClose := resp.Body.Close(); errClose != nil {
			slog.Warn("Error closing Nyaa response body", "error", errClose)
		}
	}()

	slog.Debug("Nyaa response", "status", resp.StatusCode)

	if resp.StatusCode != 200 {
		return results
	}

	doc, err := goquery.NewDocumentFromReader(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		slog.Error("Nyaa parse error", "error", err)
		return results
	}

	doc.Find("table.torrent-list tbody tr").Each(func(_ int, s *goquery.Selection) {
		if len(results) >= 20 {
			return
		}

		title := s.Find("td[colspan='2'] a").Last().AttrOr("title", "")
		if title == "" {
			title = s.Find("td[colspan='2'] a").Last().Text()
		}

		magnet, _ := s.Find("td.text-center a[href^='magnet:']").Attr("href")
		size := s.Find("td.text-center").Eq(1).Text()
		seeders := s.Find("td.text-center").Eq(3).Text()

		if title != "" && magnet != "" {
			results = append(results, Result{
				Title:   title,
				Size:    size,
				Seeders: seeders,
				Magnet:  magnet,
				Source:  "Nyaa",
			})
		}
	})

	return results
}

func searchPirateBay(query string) []Result {
	var results []Result
	apiURL := fmt.Sprintf("https://apibay.org/q.php?q=%s&cat=0", url.QueryEscape(query))

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(apiURL)
	if err != nil {
		return results
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			slog.Warn("Error closing PirateBay response body", "error", err)
		}
	}()

	var data []struct {
		Name     string `json:"name"`
		InfoHash string `json:"info_hash"`
		Seeders  string `json:"seeders"`
		Size     string `json:"size"`
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(&data); err != nil {
		return results
	}

	for _, item := range data {
		if len(results) >= 20 {
			break
		}
		if item.InfoHash == "0000000000000000000000000000000000000000" {
			continue
		}

		sizeInt, _ := strconv.ParseInt(item.Size, 10, 64)

		magnet := fmt.Sprintf("magnet:?xt=urn:btih:%s&dn=%s", item.InfoHash, url.QueryEscape(item.Name))

		results = append(results, Result{
			Title:   item.Name,
			Size:    utils.FormatBytes(sizeInt),
			Seeders: item.Seeders,
			Magnet:  magnet,
			Source:  "TPB",
		})
	}
	return results
}

func CleanMagnetLink(magnet string) string {
	if magnet == "" {
		return "Magnet not available"
	}
	if strings.HasPrefix(magnet, "magnet:?") {
		return magnet
	}
	if len(magnet) >= 32 {
		return fmt.Sprintf("magnet:?xt=urn:btih:%s", magnet)
	}
	return magnet
}
