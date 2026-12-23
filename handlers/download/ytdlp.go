package download

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strings"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/internal/downloader"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
	"github.com/google/uuid"
)

func HandleYTDLP(s *service.BotService, message *tgbotapi.Message, args string) {
	handleYTDLP(s, message, args, service.TypeYTDLP)
}

func HandleYTDLPLeech(s *service.BotService, message *tgbotapi.Message, args string) {
	handleYTDLP(s, message, args, service.TypeYTDLPLeech)
}

// defaultQuality fills in the quality from /settings if the user did not choose one.
func defaultQuality(s *service.BotService, quality string) string {
	if quality == "" {
		return s.Settings.Quality()
	}
	return quality
}

func handleYTDLP(s *service.BotService, message *tgbotapi.Message, args string, taskType service.TaskType) {
	lang := s.GetUserLanguage(message.From.ID)
	if err := s.CheckQuota(message.From.ID); err != nil {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "BATAS HARIAN HABIS", "QUOTA EXCEEDED"), utils.EscapeMarkdownV2(i18n.Error(lang, err.Error()))))
		return
	}

	url, zip, unzip, password, quality, name, subs, hardsub := utils.ParseFlags(args)
	if url == "" {
		url = textURL(message, args)
	}
	if url == "" {
		replyTranslated(s, message, "invalid_url")
		return
	}
	dests, ok := destsFrom(args)
	if !ok {
		s.Reply(message, invalidDestMessage(lang))
		return
	}

	if unzip {
		s.Reply(message, i18n.Pick(lang, "⚠️ `\\-uz` tidak berlaku untuk video, jadi diabaikan\\.", "⚠️ `\\-uz` does not apply to videos, so it is ignored\\."))
	}

	request := service.NewTask{
		Type: taskType, URL: url, FileName: name, Dests: dests,
		Zip: zip, Password: password, Quality: quality, SubtitleLangs: subs, Hardsub: hardsub,
		ChatID: message.Chat.ID, MessageID: message.MessageID, ReplyID: replyTo(message), UserID: message.From.ID,
	}
	if isYTDLPPlaylist(url) {
		go handleYTDLPPlaylist(s, message, request)
		return
	}
	if quality == "" && (strings.Contains(url, "youtube.com") || strings.Contains(url, "youtu.be")) {
		showYTDLPQualityMenu(s, message, request)
		return
	}

	request.Quality = defaultQuality(s, quality)
	task, err := s.TaskManager.CreateTask(request)
	if err != nil {
		s.HandleCreateTaskError(message.Chat.ID, message.MessageID, message.From.ID, err)
		return
	}
	s.UpdateSharedDashboard(message.Chat.ID, true)
	s.HandleAutoDelete(task)
	slog.Info("YTDLP task created", "taskID", task.ID, "type", taskType, "url", url, "fileName", name)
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

func showYTDLPQualityMenu(s *service.BotService, message *tgbotapi.Message, request service.NewTask) {
	lang := s.GetUserLanguage(message.From.ID)
	statusMsg, _ := s.Send(tgbotapi.NewMessage(message.Chat.ID, i18n.T(lang, "ytdlp_analysis")))

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	resMap, err := s.TaskManager.YTDLPEngine.GetFormats(ctx, request.URL)
	if err != nil {
		slog.Error("YTDLP analysis failed", "error", err)
		s.EditMessage(statusMsg.Chat.ID, statusMsg.MessageID, i18n.T(lang, "ytdlp_analysis_failed", utils.EscapeMarkdownV2(i18n.Error(lang, err.Error()))))
		s.AutoDeleteMessage(statusMsg.Chat.ID, statusMsg.MessageID, 20*time.Second)
		return
	}

	sortedHeights := getSortedHeights(resMap)

	sessionID := createYTDLPSession(s, request)
	keyboard := buildYTDLPKeyboard(lang, sortedHeights, resMap, sessionID)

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

func createYTDLPSession(s *service.BotService, request service.NewTask) string {
	sessionID := uuid.New().String()[:12]
	s.TaskManager.Mu.Lock()
	defer s.TaskManager.Mu.Unlock()
	s.TaskManager.YTDLPSessions[sessionID] = &service.YTDLPSession{Request: request, CreatedAt: time.Now()}
	return sessionID
}

func buildYTDLPKeyboard(lang string, heights []int, resMap map[int]downloader.FormatInfo, sessionID string) tgbotapi.InlineKeyboardMarkup {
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
		tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Terbaik", "Best"), "ytdlp_q:best:"+sessionID),
		tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Audio saja", "Audio only"), "ytdlp_q:audio:"+sessionID)))
	return tgbotapi.NewInlineKeyboardMarkup(rows...)
}

func YTDLPQualityCallbackHandler(s *service.BotService, callback *tgbotapi.CallbackQuery, parts []string) {
	lang := s.GetUserLanguage(callback.From.ID)
	if len(parts) < 3 {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "❌ Sesi kedaluwarsa", "❌ This session has expired")))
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
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "❌ Sesi tidak ditemukan", "❌ Session not found")))
		return
	}

	_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "✅ Memulai download...", "✅ Starting the download...")))

	s.TaskManager.Mu.Lock()
	s.TaskManager.LastStatusMsg[callback.Message.Chat.ID] = callback.Message.MessageID
	s.TaskManager.Mu.Unlock()

	request := session.Request
	request.Quality = quality
	request.UserID = callback.From.ID
	request.MessageID = callback.Message.MessageID
	task, err := s.TaskManager.CreateTask(request)
	if err != nil {
		s.HandleCreateTaskError(callback.Message.Chat.ID, callback.Message.MessageID, callback.From.ID, err)
		return
	}
	s.UpdateSharedDashboard(callback.Message.Chat.ID, false)
	slog.Info("YTDLP task created from callback", "taskID", task.ID, "type", request.Type, "quality", quality)
}

const maxPlaylistItems = 50

var playlistItemDelay = 2 * time.Second

func handleYTDLPPlaylist(s *service.BotService, message *tgbotapi.Message, request service.NewTask) {
	lang := s.GetUserLanguage(message.From.ID)
	statusMsg, _ := s.Send(tgbotapi.NewMessage(message.Chat.ID, i18n.T(lang, "ytdlp_analysis")))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	metadata, err := s.TaskManager.YTDLPEngine.GetPlaylistMetadata(ctx, request.URL)
	if err != nil {
		slog.Error("Playlist analysis failed", "error", err)
		s.EditMessage(statusMsg.Chat.ID, statusMsg.MessageID, i18n.T(lang, "ytdlp_analysis_failed", utils.EscapeMarkdownV2(i18n.Error(lang, err.Error()))))
		return
	}

	found := len(metadata.Entries)
	if found == 0 {
		s.EditMessage(statusMsg.Chat.ID, statusMsg.MessageID, i18n.Pick(lang, "❌ *Error*\n\nPlaylist kosong atau tidak ditemukan video\\.", "❌ *Error*\n\nThe playlist is empty or has no videos\\."))
		return
	}

	text := fmt.Sprintf(i18n.Pick(lang, "✅ *Playlist Diterima*\n\n🏷️ *Judul:* %s\n📦 *Jumlah Item:* %d", "✅ *Playlist Received*\n\n🏷️ *Title:* %s\n📦 *Items:* %d"), utils.EscapeMarkdownV2(metadata.Title), found)
	if found > maxPlaylistItems {
		text += fmt.Sprintf(i18n.Pick(lang, "\n\nHanya %d video pertama yang diunduh\\.", "\n\nOnly the first %d videos are downloaded\\."), maxPlaylistItems)
		metadata.Entries = metadata.Entries[:maxPlaylistItems]
	}
	s.EditMessage(statusMsg.Chat.ID, statusMsg.MessageID, text+i18n.Pick(lang, "\n\nSedang memproses item playlist\\.\\.\\.", "\n\nProcessing the playlist items\\.\\.\\."))

	queuePlaylist(s, metadata, request)
}

func queuePlaylist(s *service.BotService, metadata *downloader.PlaylistMetadata, request service.NewTask) {
	total := len(metadata.Entries)
	parent := request
	parent.FileName = metadata.Title
	parentTask, err := s.TaskManager.CreatePlaylistParentTask(parent, total)
	if err != nil {
		s.HandleCreateTaskError(request.ChatID, request.MessageID, request.UserID, err)
		return
	}

	for i, entry := range metadata.Entries {
		item := request
		item.Quality = defaultQuality(s, request.Quality)
		item.URL = entry.URL
		if item.URL == "" {
			item.URL = "https://www.youtube.com/watch?v=" + entry.ID
		}
		switch {
		case request.FileName != "":
			item.FileName = fmt.Sprintf("%02d %s", i+1, request.FileName)
		case entry.Title != "":
			item.FileName = entry.Title
		default:
			item.FileName = fmt.Sprintf("video_%d", i+1)
		}

		if _, err := s.TaskManager.CreatePlaylistSubTask(parentTask, item, i+1, total); err != nil {
			// The playlist was cancelled or the daily limit is reached, so the remaining videos would fail too.
			s.TaskManager.SetPlaylistTotal(parentTask, i)
			if !errors.Is(err, domain.ErrTaskCancelled) {
				s.HandleCreateTaskError(request.ChatID, request.MessageID, request.UserID, err)
			}
			return
		}
		s.UpdateSharedDashboard(request.ChatID, false)
		time.Sleep(playlistItemDelay)
	}
}
