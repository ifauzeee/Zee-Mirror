package basic

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"zee-mirror/handlers/file"
	"zee-mirror/handlers/storage"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

var menuButton = tgbotapi.NewInlineKeyboardButtonData("Menu", "dashboard:back")

// showPage replaces the menu with a page that has a way back.
func showPage(s *service.BotService, callback *tgbotapi.CallbackQuery, text string) {
	lang := s.GetUserLanguage(callback.From.ID)
	kb := tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(menuButton,
		tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Tutup", "Close"), "dashboard:"+CmdClose)))
	s.EditMessageWithMarkup(callback.Message.Chat.ID, callback.Message.MessageID, text, &kb)
}

func HandleDashboardCallback(s *service.BotService, callback *tgbotapi.CallbackQuery) {
	lang := s.GetUserLanguage(callback.From.ID)
	_, action, _ := strings.Cut(callback.Data, ":")
	action, page, _ := strings.Cut(action, ":")
	chatID, messageID := callback.Message.Chat.ID, callback.Message.MessageID
	message := &tgbotapi.Message{Chat: callback.Message.Chat, From: callback.From}

	// Answered first: Telegram shows a loading button until then, and some pages take a while.
	_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, ""))

	switch action {
	case "page":
		number, _ := strconv.Atoi(page)
		s.TaskManager.Mu.Lock()
		s.TaskManager.StatusPages[chatID] = number
		// Without this the new page waits for the next regular update.
		delete(s.TaskManager.LastTasksCount, chatID)
		s.TaskManager.Mu.Unlock()
		s.UpdateSharedDashboard(chatID, false)
	case "status":
		s.HandleStatus(message)
	case "ping":
		start := time.Now()
		showPage(s, callback, i18n.Pick(lang, "🏓 *Mengukur\\.\\.\\.*", "🏓 *Pinging\\.\\.\\.*"))
		showPage(s, callback, fmt.Sprintf("🏓 *Pong\\!* `%v`", time.Since(start).Round(time.Millisecond)))
	case "speed":
		showPage(s, callback, i18n.Pick(lang, "🚀 *Menjalankan speedtest\\.\\.\\.*", "🚀 *Running a speedtest\\.\\.\\.*"))
		go func() {
			text, _, _ := speedtest(lang)
			showPage(s, callback, text)
		}()
	case "stats":
		showStats(s, callback)
	case "storage":
		storage.ShowStorages(s, message, messageID)
	case "files":
		file.ShowDriveList(s, message, "", messageID, 0)
	case "media":
		showPage(s, callback, mediaMenuText(lang))
	case "system":
		showPage(s, callback, s.FormatSystemStats(lang, s.GetSystemStats()))
	case "back":
		kb := service.GetStartKeyboard(lang)
		s.EditMessageWithMarkup(chatID, messageID, service.GetWelcomeMessage(lang, callback.From.FirstName), &kb)
	case CmdClose:
		_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(chatID, messageID))
	default:
		slog.Warn("Unknown dashboard button", "data", callback.Data)
	}
}

func showStats(s *service.BotService, callback *tgbotapi.CallbackQuery) {
	lang := s.GetUserLanguage(callback.From.ID)
	ctx := context.Background()
	stats, err := s.DB.GetBotStats(ctx)
	if err != nil {
		showPage(s, callback, i18n.Pick(lang, "❌ *Gagal mengambil statistik*", "❌ *Could not load the statistics*"))
		return
	}
	userStats, _ := s.DB.GetUserStats(ctx, callback.From.ID)
	dailyStats, _ := s.DB.GetTodayStats(ctx)
	userDailyStats, _ := s.DB.GetUserTodayStats(ctx, callback.From.ID)

	kb := statsKeyboardFor(lang, callback.Message)
	s.EditMessageWithMarkup(callback.Message.Chat.ID, callback.Message.MessageID,
		FormatStatsMessage(lang, stats, userStats, dailyStats, userDailyStats), &kb)
}

func mediaMenuText(lang string) string {
	return service.ProfessionalMessage(i18n.Pick(lang, "ALAT MEDIA", "MEDIA TOOLS"), i18n.Pick(lang,
		"Perintah untuk video/audio:\n\n"+
			"• `/extractaudio` ─ Ambil audio dari video\n"+
			"• `/compress` ─ Kompres ukuran video\n"+
			"• `/thumbnail` ─ Buat thumbnail\n"+
			"• `/screenshots` ─ Ambil beberapa screenshot\n"+
			"• `/subtitle` ─ Tambahkan subtitle \\(soft\\-sub\\)\n"+
			"• `/hardsub` ─ Bakar subtitle ke video \\(hard\\-sub\\)\n"+
			"• `/rescale` ─ Ubah resolusi video\n"+
			"• `/convert` ─ Ubah format file\n"+
			"• `/mediainfo` ─ Info detail file\n\n"+
			"💡 *Cara pakai:* Reply ke file video dengan perintah di atas",
		"Commands for video/audio:\n\n"+
			"• `/extractaudio` ─ Extract the audio of a video\n"+
			"• `/compress` ─ Make a video smaller\n"+
			"• `/thumbnail` ─ Create a thumbnail\n"+
			"• `/screenshots` ─ Take several screenshots\n"+
			"• `/subtitle` ─ Add a subtitle \\(soft\\-sub\\)\n"+
			"• `/hardsub` ─ Burn a subtitle into the video \\(hard\\-sub\\)\n"+
			"• `/rescale` ─ Change the resolution of a video\n"+
			"• `/convert` ─ Convert to another format\n"+
			"• `/mediainfo` ─ Details of a file\n\n"+
			"💡 *How to use:* Reply to a video file with one of these commands"))
}
