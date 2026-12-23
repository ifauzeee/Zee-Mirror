package basic

import (
	"log/slog"
	"strings"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// helpCategories has every category a command can be registered with, in menu order.
var helpCategories = []struct{ key, label, title string }{
	{"download", "Download", "📥 DOWNLOAD"},
	{"monitor", "Monitor", "📊 MONITOR & SYSTEM"},
	{"files", "Files", "📁 STORAGE & FILES"},
	{"media", "Media", "🎞️ MEDIA TOOLS"},
	{"task", "Task", "📋 TASK MANAGEMENT"},
	{"storage", "Storage", "💾 STORAGE"},
	{"admin", "Admin", "👑 ADMINISTRATION"},
	{"general", "Umum", "🛠️ GENERAL"},
}

func HandleHelpCallback(s *service.BotService, callback *tgbotapi.CallbackQuery) {
	_, action, _ := strings.Cut(callback.Data, ":")
	if action == CmdClose {
		_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(callback.Message.Chat.ID, callback.Message.MessageID))
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, "Closed"))
		return
	}

	text, kb := helpPage(s.GetUserLanguage(callback.From.ID), action)
	editMsg := tgbotapi.NewEditMessageText(callback.Message.Chat.ID, callback.Message.MessageID, text)
	editMsg.ParseMode = tgbotapi.ModeMarkdownV2
	editMsg.ReplyMarkup = &kb
	answer := ""
	if _, err := s.Send(editMsg); err != nil {
		slog.Error("Error editing help message", "error", err)
		answer = "❌ Error loading menu"
	}
	_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, answer))
}

// helpPage builds the page of a help button: a category lists its commands, a command shows its details and
// anything else is the main menu.
func helpPage(lang, action string) (string, tgbotapi.InlineKeyboardMarkup) {
	btn := tgbotapi.NewInlineKeyboardButtonData
	back := tgbotapi.NewInlineKeyboardRow(btn("Kembali", "help:main"))

	if action == "all" {
		return GenerateAllCommandsHelp(registeredCommands), tgbotapi.NewInlineKeyboardMarkup(back)
	}
	for _, cat := range helpCategories {
		if cat.key != action {
			continue
		}
		var buttons []tgbotapi.InlineKeyboardButton
		for _, cmd := range registeredCommands {
			if cmd.Category == cat.key {
				buttons = append(buttons, btn("/"+cmd.Name, "help:cmd_"+cmd.Name))
			}
		}
		return service.ProfessionalMessage(cat.title, "Pilih command untuk melihat detail lengkap:"),
			tgbotapi.NewInlineKeyboardMarkup(append(helpRows(buttons, 3), back)...)
	}
	if name, ok := strings.CutPrefix(action, "cmd_"); ok {
		for _, cmd := range registeredCommands {
			if cmd.Name != name {
				continue
			}
			text := service.ProfessionalMessage("/"+cmd.Name, utils.EscapeMarkdownV2(cmd.Description))
			if cmd.Detail != nil {
				text = cmd.Detail()
			}
			return text, tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(btn("Kembali", "help:"+cmd.Category)))
		}
	}

	var buttons []tgbotapi.InlineKeyboardButton
	for _, cat := range helpCategories {
		buttons = append(buttons, btn(cat.label, "help:"+cat.key))
	}
	rows := append(helpRows(buttons, 2),
		tgbotapi.NewInlineKeyboardRow(btn("Semua command", "help:all"), btn("Tutup", "help:"+CmdClose)))
	return service.GetHelpMainText(lang), tgbotapi.NewInlineKeyboardMarkup(rows...)
}

func helpRows(btns []tgbotapi.InlineKeyboardButton, perRow int) [][]tgbotapi.InlineKeyboardButton {
	var rows [][]tgbotapi.InlineKeyboardButton
	for i := 0; i < len(btns); i += perRow {
		rows = append(rows, btns[i:min(i+perRow, len(btns))])
	}
	return rows
}
