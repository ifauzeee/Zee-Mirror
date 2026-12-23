package basic

import (
	"log/slog"
	"strings"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

// helpCategories has every category a command can be registered with, in menu order.
var helpCategories = []struct {
	key          string
	label, title i18n.Text
}{
	{"download", i18n.Text{Indonesian: "Download", English: "Download"}, i18n.Text{Indonesian: "📥 DOWNLOAD", English: "📥 DOWNLOAD"}},
	{"monitor", i18n.Text{Indonesian: "Pemantauan", English: "Monitor"}, i18n.Text{Indonesian: "📊 PEMANTAUAN", English: "📊 MONITOR"}},
	{"files", i18n.Text{Indonesian: "File", English: "Files"}, i18n.Text{Indonesian: "📁 FILE", English: "📁 FILES"}},
	{"media", i18n.Text{Indonesian: "Media", English: "Media"}, i18n.Text{Indonesian: "🎞️ ALAT MEDIA", English: "🎞️ MEDIA TOOLS"}},
	{"task", i18n.Text{Indonesian: "Task", English: "Tasks"}, i18n.Text{Indonesian: "📋 KELOLA TASK", English: "📋 TASKS"}},
	{"storage", i18n.Text{Indonesian: "Storage", English: "Storage"}, i18n.Text{Indonesian: "💾 STORAGE", English: "💾 STORAGE"}},
	{"admin", i18n.Text{Indonesian: "Admin", English: "Admin"}, i18n.Text{Indonesian: "👑 ADMINISTRASI", English: "👑 ADMINISTRATION"}},
	{"general", i18n.Text{Indonesian: "Umum", English: "General"}, i18n.Text{Indonesian: "🛠️ UMUM", English: "🛠️ GENERAL"}},
}

func HandleHelpCallback(s *service.BotService, callback *tgbotapi.CallbackQuery) {
	lang := s.GetUserLanguage(callback.From.ID)
	_, action, _ := strings.Cut(callback.Data, ":")
	if action == CmdClose {
		_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(callback.Message.Chat.ID, callback.Message.MessageID))
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "Ditutup", "Closed")))
		return
	}

	text, kb := helpPage(s.GetUserLanguage(callback.From.ID), action)
	editMsg := tgbotapi.NewEditMessageText(callback.Message.Chat.ID, callback.Message.MessageID, text)
	editMsg.ParseMode = tgbotapi.ModeMarkdownV2
	editMsg.ReplyMarkup = &kb
	answer := ""
	if _, err := s.Send(editMsg); err != nil {
		slog.Error("Error editing help message", "error", err)
		answer = i18n.Pick(lang, "❌ Gagal memuat menu", "❌ Could not load the menu")
	}
	_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, answer))
}

// helpPage builds the page of a help button: a category lists its commands, a command shows its details and
// anything else is the main menu.
func helpPage(lang, action string) (string, tgbotapi.InlineKeyboardMarkup) {
	btn := tgbotapi.NewInlineKeyboardButtonData
	back := tgbotapi.NewInlineKeyboardRow(btn(i18n.Pick(lang, "Kembali", "Back"), "help:main"))

	if action == "all" {
		return GenerateAllCommandsHelp(lang, registeredCommands), tgbotapi.NewInlineKeyboardMarkup(back)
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
		return service.ProfessionalMessage(cat.title.In(lang), i18n.Pick(lang, "Pilih perintah untuk melihat detailnya:", "Choose a command to see its details:")),
			tgbotapi.NewInlineKeyboardMarkup(append(helpRows(buttons, 3), back)...)
	}
	if name, ok := strings.CutPrefix(action, "cmd_"); ok {
		for _, cmd := range registeredCommands {
			if cmd.Name != name {
				continue
			}
			text := service.ProfessionalMessage("/"+cmd.Name, utils.EscapeMarkdownV2(cmd.Description.In(lang)))
			if cmd.Detail != nil {
				text = cmd.Detail(lang)
			}
			return text, tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(btn(i18n.Pick(lang, "Kembali", "Back"), "help:"+cmd.Category)))
		}
	}

	var buttons []tgbotapi.InlineKeyboardButton
	for _, cat := range helpCategories {
		buttons = append(buttons, btn(cat.label.In(lang), "help:"+cat.key))
	}
	rows := append(helpRows(buttons, 2),
		tgbotapi.NewInlineKeyboardRow(btn(i18n.Pick(lang, "Semua perintah", "All commands"), "help:all"), btn(i18n.Pick(lang, "Tutup", "Close"), "help:"+CmdClose)))
	return service.GetHelpMainText(lang), tgbotapi.NewInlineKeyboardMarkup(rows...)
}

func helpRows(btns []tgbotapi.InlineKeyboardButton, perRow int) [][]tgbotapi.InlineKeyboardButton {
	var rows [][]tgbotapi.InlineKeyboardButton
	for i := 0; i < len(btns); i += perRow {
		rows = append(rows, btns[i:min(i+perRow, len(btns))])
	}
	return rows
}
