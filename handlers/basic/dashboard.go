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
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

var menuButton = tgbotapi.NewInlineKeyboardButtonData("Menu", "dashboard:back")

// showPage replaces the menu with a page that has a way back.
func showPage(s *service.BotService, callback *tgbotapi.CallbackQuery, text string) {
	kb := tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(menuButton,
		tgbotapi.NewInlineKeyboardButtonData("Tutup", "dashboard:"+CmdClose)))
	s.EditMessageWithMarkup(callback.Message.Chat.ID, callback.Message.MessageID, text, &kb)
}

func HandleDashboardCallback(s *service.BotService, callback *tgbotapi.CallbackQuery) {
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
		showPage(s, callback, "🏓 *Pinging\\.\\.\\.*")
		showPage(s, callback, fmt.Sprintf("🏓 *Pong\\!* `%v`", time.Since(start).Round(time.Millisecond)))
	case "speed":
		showPage(s, callback, "🚀 *Running Speedtest\\.\\.\\.*")
		go showSpeed(s, callback)
	case "stats":
		showStats(s, callback)
	case "storage":
		storage.ShowStorages(s, message, messageID)
	case "files":
		file.ShowDriveList(s, message, "", messageID, 0)
	case "media":
		showPage(s, callback, mediaMenuText)
	case "system":
		showPage(s, callback, s.FormatSystemStats(s.GetSystemStats()))
	case "back":
		lang := s.GetUserLanguage(callback.From.ID)
		kb := service.GetStartKeyboard(lang)
		s.EditMessageWithMarkup(chatID, messageID, service.GetWelcomeMessage(lang, callback.From.FirstName), &kb)
	case CmdClose:
		_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(chatID, messageID))
	default:
		slog.Warn("Unknown dashboard button", "data", callback.Data)
	}
}

func showSpeed(s *service.BotService, callback *tgbotapi.CallbackQuery) {
	output, err := execCommand(context.Background(), "speedtest-cli", "--simple").CombinedOutput()
	if err != nil {
		showPage(s, callback, fmt.Sprintf("❌ *Speedtest Error*\n\n`%s`", utils.EscapeMarkdownV2Code(err.Error())))
		return
	}
	var result strings.Builder
	result.WriteString("🚀 *Speedtest Result*\n\n")
	for line := range strings.Lines(string(output)) {
		fmt.Fprintf(&result, "• `%s`\n", utils.EscapeMarkdownV2Code(strings.TrimSpace(line)))
	}
	showPage(s, callback, result.String())
}

func showStats(s *service.BotService, callback *tgbotapi.CallbackQuery) {
	ctx := context.Background()
	stats, err := s.DB.GetBotStats(ctx)
	if err != nil {
		showPage(s, callback, "❌ *Gagal mengambil statistik*")
		return
	}
	userStats, _ := s.DB.GetUserStats(ctx, callback.From.ID)
	dailyStats, _ := s.DB.GetTodayStats(ctx)
	userDailyStats, _ := s.DB.GetUserTodayStats(ctx, callback.From.ID)

	kb := statsKeyboardFor(callback.Message)
	s.EditMessageWithMarkup(callback.Message.Chat.ID, callback.Message.MessageID,
		FormatStatsMessage(stats, userStats, dailyStats, userDailyStats), &kb)
}

var mediaMenuText = service.ProfessionalMessage("MEDIA PROCESSING", "Operasi media untuk video/audio:\n\n"+
	"• `/extractaudio` ─ Ambil audio dari video\n"+
	"• `/compress` ─ Kompres ukuran video\n"+
	"• `/thumbnail` ─ Generate thumbnail\n"+
	"• `/screenshots` ─ Multi screenshot\n"+
	"• `/subtitle` ─ Soft\\-sub \\(Embed subtitle\\)\n"+
	"• `/hardsub` ─ Hard\\-sub \\(Burn subtitle\\)\n"+
	"• `/rescale` ─ Ubah resolusi video\n"+
	"• `/convert` ─ Konversi format file\n"+
	"• `/mediainfo` ─ Info detail file\n\n"+
	"💡 *Cara pakai:* Reply ke file video dengan command")
