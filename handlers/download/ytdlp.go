package download

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strings"
	"time"

	"zee-mirror/internal/downloader"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/google/uuid"
)

func HandleYTDLP(s *service.BotService, message *tgbotapi.Message, args string) {
	if err := s.CheckQuota(message.From.ID); err != nil {
		s.Reply(message, service.GetErrorMessage("QUOTA EXCEEDED", err.Error()))
		return
	}

	url, zip, unzip, password, quality, name, subs, hardsub := utils.ParseFlags(args)
	_ = unzip

	if url == "" {
		url = utils.ExtractURLFromText(args)
	}

	if url == "" {
		lang := s.GetUserLanguage(message.From.ID)
		msg := tgbotapi.NewMessage(message.Chat.ID, i18n.T(lang, "invalid_url"))
		msg.ParseMode = tgbotapi.ModeMarkdownV2
		_, _ = s.Send(msg)
		return
	}

	dests, ok := destsFrom(args)
	if !ok {
		s.Reply(message, invalidDestMessage)
		return
	}
	if isYTDLPPlaylist(url) {
		go handleYTDLPPlaylist(s, message, url, name, zip, password, quality, subs, hardsub, dests, service.TypeYTDLP)
		return
	}

	handleYTDLPGeneric(s, message, args, service.TypeYTDLP)
}

func HandleYTDLPLeech(s *service.BotService, message *tgbotapi.Message, args string) {
	if err := s.CheckQuota(message.From.ID); err != nil {
		s.Reply(message, service.GetErrorMessage("QUOTA EXCEEDED", err.Error()))
		return
	}

	url, zip, unzip, password, quality, name, subs, hardsub := utils.ParseFlags(args)
	_ = unzip
	if url == "" {
		url = utils.ExtractURLFromText(args)
	}

	if url == "" {
		lang := s.GetUserLanguage(message.From.ID)
		msg := tgbotapi.NewMessage(message.Chat.ID, i18n.T(lang, "invalid_url"))
		msg.ParseMode = tgbotapi.ModeMarkdownV2
		_, _ = s.Send(msg)
		return
	}

	dests, ok := destsFrom(args)
	if !ok {
		s.Reply(message, invalidDestMessage)
		return
	}
	if isYTDLPPlaylist(url) {
		go handleYTDLPPlaylist(s, message, url, name, zip, password, quality, subs, hardsub, dests, service.TypeYTDLPLeech)
		return
	}

	handleYTDLPGeneric(s, message, args, service.TypeYTDLPLeech)
}

// defaultQuality fills in the quality from /settings if the user did not choose one.
func defaultQuality(s *service.BotService, quality string) string {
	if quality == "" {
		return s.Settings.Quality()
	}
	return quality
}

func handleYTDLPGeneric(s *service.BotService, message *tgbotapi.Message, args string, taskType service.TaskType) {
	url, zip, _, password, quality, name, subs, hardsub := utils.ParseFlags(args)
	if url == "" {
		url = utils.ExtractURLFromText(args)
	}

	if url == "" && message.ReplyToMessage != nil {
		replyText := message.ReplyToMessage.Text
		if replyText == "" {
			replyText = message.ReplyToMessage.Caption
		}
		url = utils.ExtractURLFromText(replyText)
	}

	if url == "" {
		lang := s.GetUserLanguage(message.From.ID)
		msg := tgbotapi.NewMessage(message.Chat.ID, i18n.T(lang, "invalid_url"))
		msg.ParseMode = tgbotapi.ModeMarkdownV2
		if sentMsg, err := s.Send(msg); err == nil {
			s.AutoDeleteMessage(message.Chat.ID, sentMsg.MessageID, 30*time.Second)
		}
		return
	}

	dests, ok := destsFrom(args)
	if !ok {
		s.Reply(message, invalidDestMessage)
		return
	}

	if quality == "" && (strings.Contains(url, "youtube.com") || strings.Contains(url, "youtu.be")) {
		showYTDLPQualityMenu(s, message, url, name, zip, password, dests, taskType)
		return
	}

	quality = defaultQuality(s, quality)

	replyID := 0
	if message.ReplyToMessage != nil {
		replyID = message.ReplyToMessage.MessageID
	}

	fileName := name

	task, err := s.TaskManager.CreateTask(taskType, url, fileName, message.Chat.ID, message.MessageID, replyID, message.From.ID, zip, false, password, quality, 0, subs, hardsub, dests...)
	if err != nil {
		s.HandleCreateTaskError(message.Chat.ID, message.MessageID, err)
		return
	}
	s.UpdateSharedDashboard(message.Chat.ID, true)
	s.HandleAutoDelete(task)
	slog.Info("YTDLP task created", "taskID", task.ID, "type", taskType, "url", url, "fileName", fileName)
}

func isYTDLPPlaylist(rawURL string) bool {
	if strings.Contains(rawURL, "watch?v=") {
		return false
	}
	if strings.Contains(rawURL, "/playlist?") || strings.Contains(rawURL, "&list=") {
		return true
	}
	// Other sites use these paths for single videos, e.g. tiktok.com/@name/video/123.
	u, err := url.Parse(rawURL)
	if err != nil || (u.Hostname() != "youtube.com" && !strings.HasSuffix(u.Hostname(), ".youtube.com")) {
		return false
	}
	for _, p := range []string{"/@", "/channel/", "/c/", "/user/"} {
		if strings.HasPrefix(u.Path, p) {
			return true
		}
	}
	return false
}

func showYTDLPQualityMenu(s *service.BotService, message *tgbotapi.Message, url, name string, zip bool, password string, dests []string, taskType service.TaskType) {
	lang := s.GetUserLanguage(message.From.ID)
	if isYTDLPPlaylist(url) {
		msg := tgbotapi.NewMessage(message.Chat.ID, i18n.T(lang, "ytdlp_playlist_error"))
		msg.ParseMode = tgbotapi.ModeMarkdownV2
		sentMsg, _ := s.Send(msg)
		s.AutoDeleteMessage(message.Chat.ID, sentMsg.MessageID, 15*time.Second)
		return
	}

	statusMsg, _ := s.Send(tgbotapi.NewMessage(message.Chat.ID, i18n.T(lang, "ytdlp_analysis")))

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	resMap, err := s.TaskManager.YTDLPEngine.GetFormats(ctx, url)
	if err != nil {
		slog.Error("YTDLP analysis failed", "error", err)
		s.EditMessage(statusMsg.Chat.ID, statusMsg.MessageID, i18n.T(lang, "ytdlp_analysis_failed", utils.EscapeMarkdownV2(err.Error())))
		s.AutoDeleteMessage(statusMsg.Chat.ID, statusMsg.MessageID, 20*time.Second)
		return
	}

	sortedHeights := getSortedHeights(resMap)

	sessionID := createYTDLPSession(s, url, name, zip, password, dests, taskType)
	keyboard := buildYTDLPKeyboard(sortedHeights, resMap, sessionID)

	text := i18n.T(lang, "ytdlp_select_quality")
	if len(sortedHeights) == 0 {
		text = i18n.T(lang, "ytdlp_no_resolution")
	}

	editMsg := tgbotapi.NewEditMessageText(statusMsg.Chat.ID, statusMsg.MessageID, text)
	editMsg.ParseMode = tgbotapi.ModeMarkdownV2
	editMsg.ReplyMarkup = &keyboard
	_, _ = s.Send(editMsg)
}

func getSortedHeights(resMap map[int]downloader.FormatInfo) []int {
	var heights []int
	for h := range resMap {
		if h > 0 {
			heights = append(heights, h)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(heights)))
	return heights
}

func createYTDLPSession(s *service.BotService, url, name string, zip bool, password string, dests []string, taskType service.TaskType) string {
	sessionID := uuid.New().String()[:12]
	s.TaskManager.Mu.Lock()
	defer s.TaskManager.Mu.Unlock()
	s.TaskManager.YTDLPSessions[sessionID] = &service.YTDLPSession{
		URL:      url,
		FileName: name,
		Zip:      zip,
		Password: password,
		Dests:    dests,
		Type:     taskType,
	}
	return sessionID
}

func buildYTDLPKeyboard(heights []int, resMap map[int]downloader.FormatInfo, sessionID string) tgbotapi.InlineKeyboardMarkup {
	var btns []tgbotapi.InlineKeyboardButton
	for _, h := range heights {
		label := fmt.Sprintf("%dp", h)
		info := resMap[h]
		if info.FPS > 30 {
			label += fmt.Sprintf("%.0f", info.FPS)
		}
		if info.Size > 0 {
			label += " (" + utils.FormatBytes(info.Size) + ")"
		}
		btns = append(btns, tgbotapi.NewInlineKeyboardButtonData(label, fmt.Sprintf("ytdlp_q:%d:%s", h, sessionID)))
	}

	var rows [][]tgbotapi.InlineKeyboardButton
	for i := 0; i < len(btns); i += 2 {
		rows = append(rows, btns[i:min(i+2, len(btns))])
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Terbaik", "ytdlp_q:best:"+sessionID),
		tgbotapi.NewInlineKeyboardButtonData("Audio saja", "ytdlp_q:audio:"+sessionID)))
	return tgbotapi.NewInlineKeyboardMarkup(rows...)
}

func YTDLPQualityCallbackHandler(s *service.BotService, callback *tgbotapi.CallbackQuery, parts []string) {
	if len(parts) < 3 {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, "❌ Sesi kadaluarsa"))
		return
	}

	quality := parts[1]
	sessionID := parts[2]

	if quality == "best" {
		quality = ""
	}

	s.TaskManager.Mu.Lock()
	session, exists := s.TaskManager.YTDLPSessions[sessionID]
	if exists {
		delete(s.TaskManager.YTDLPSessions, sessionID)
	}
	s.TaskManager.Mu.Unlock()

	if !exists {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, "❌ Sesi tidak ditemukan"))
		return
	}

	_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, "✅ Memulai download..."))

	s.TaskManager.Mu.Lock()
	s.TaskManager.LastStatusMsg[callback.Message.Chat.ID] = callback.Message.MessageID
	s.TaskManager.Mu.Unlock()

	replyID := 0
	if callback.Message.ReplyToMessage != nil {
		replyID = callback.Message.ReplyToMessage.MessageID
	}
	fileName := session.FileName

	task, err := s.TaskManager.CreateTask(session.Type, session.URL, fileName, callback.Message.Chat.ID, callback.Message.MessageID, replyID, callback.From.ID, session.Zip, false, session.Password, quality, 0, "", false, session.Dests...)
	if err != nil {
		s.HandleCreateTaskError(callback.Message.Chat.ID, callback.Message.MessageID, err)
		return
	}
	s.UpdateSharedDashboard(callback.Message.Chat.ID, false)
	slog.Info("YTDLP task created from callback", "taskID", task.ID, "type", session.Type, "quality", quality)
}

func handleYTDLPPlaylist(s *service.BotService, message *tgbotapi.Message, url, name string, zip bool, password, quality, subs string, hardsub bool, dests []string, taskType service.TaskType) {
	lang := s.GetUserLanguage(message.From.ID)
	statusMsg, _ := s.Send(tgbotapi.NewMessage(message.Chat.ID, i18n.T(lang, "ytdlp_analysis")))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	metadata, err := s.TaskManager.YTDLPEngine.GetPlaylistMetadata(ctx, url)
	if err != nil {
		slog.Error("Playlist analysis failed", "error", err)
		s.EditMessage(statusMsg.Chat.ID, statusMsg.MessageID, i18n.T(lang, "ytdlp_analysis_failed", utils.EscapeMarkdownV2(err.Error())))
		return
	}

	if len(metadata.Entries) == 0 {
		s.EditMessage(statusMsg.Chat.ID, statusMsg.MessageID, "❌ *Error*\n\nPlaylist kosong atau tidak ditemukan video\\.")
		return
	}

	totalItems := len(metadata.Entries)
	s.EditMessage(statusMsg.Chat.ID, statusMsg.MessageID, fmt.Sprintf("✅ *Playlist Diterima*\n\n🏷️ *Judul:* %s\n📦 *Jumlah Item:* %d\n\nSedang memproses item playlist\\.\\.\\.", utils.EscapeMarkdownV2(metadata.Title), totalItems))

	go handlePlaylistDownload(s, message, metadata, name, zip, password, quality, subs, hardsub, dests, taskType)
}

func handlePlaylistDownload(s *service.BotService, message *tgbotapi.Message, metadata *downloader.PlaylistMetadata, name string, _ bool, _, quality, _ string, _ bool, dests []string, taskType service.TaskType) {
	parentTask, err := s.TaskManager.CreatePlaylistParentTask(
		metadata.Title,
		metadata.Entries[0].URL,
		message.Chat.ID,
		message.MessageID,
		message.From.ID,
		len(metadata.Entries),
		dests...,
	)
	if err != nil {
		s.HandleCreateTaskError(message.Chat.ID, message.MessageID, err)
		return
	}

	totalItems := len(metadata.Entries)
	if totalItems > 50 {
		totalItems = 50
	}

	for i := 0; i < totalItems; i++ {
		entry := metadata.Entries[i]

		itemURL := entry.URL
		if itemURL == "" {
			itemURL = "https://www.youtube.com/watch?v=" + entry.ID
		}

		fileName := name
		if fileName == "" {
			fileName = entry.Title
		}
		if fileName == "" {
			fileName = fmt.Sprintf("video_%d", i+1)
		}

		_, err := s.TaskManager.CreatePlaylistSubTask(
			parentTask,
			itemURL,
			fileName,
			i+1,
			len(metadata.Entries),
			taskType,
			defaultQuality(s, quality),
		)
		if err != nil {
			// The daily limit is reached, so the remaining videos would fail too.
			s.HandleCreateTaskError(message.Chat.ID, message.MessageID, err)
			return
		}
		s.UpdateSharedDashboard(message.Chat.ID, false)
		time.Sleep(2 * time.Second)
	}
}
