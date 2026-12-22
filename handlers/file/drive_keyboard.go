package file

import (
	"path"
	"strings"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// Telegram allows at most 100 buttons per message and 64 bytes of callback
// data, so entries are capped and paths go through the bot's path cache.
const maxDriveButtons = 30

func driveEntryButton(s *service.BotService, f service.DriveFile, fullPath string) tgbotapi.InlineKeyboardButton {
	action, icon := "i", getFileIcon(f.Name)
	if f.IsDir {
		action, icon = "c", IconFolder
	}
	label := icon + " " + utils.TruncateString(f.Name, 28)
	return tgbotapi.NewInlineKeyboardButtonData(label, "dr:"+action+":id:"+s.StorePath(fullPath))
}

func driveRows(btns []tgbotapi.InlineKeyboardButton) [][]tgbotapi.InlineKeyboardButton {
	var rows [][]tgbotapi.InlineKeyboardButton
	for i := 0; i < len(btns); i += 2 {
		rows = append(rows, btns[i:min(i+2, len(btns))])
	}
	return rows
}

func parentButton(s *service.BotService, relPath, label string) tgbotapi.InlineKeyboardButton {
	parent := path.Dir(strings.TrimSuffix(relPath, "/"))
	if parent == "." || parent == "/" {
		return tgbotapi.NewInlineKeyboardButtonData(label, "dr:h")
	}
	return tgbotapi.NewInlineKeyboardButtonData(label, "dr:c:id:"+s.StorePath(parent))
}

func buildDriveNavigationKeyboard(s *service.BotService, files []service.DriveFile, relPath string) tgbotapi.InlineKeyboardMarkup {
	var btns []tgbotapi.InlineKeyboardButton
	for i, f := range files {
		if i >= maxDriveButtons {
			break
		}
		full := f.Name
		if rel := strings.TrimSuffix(relPath, "/"); rel != "" {
			full = rel + "/" + f.Name
		}
		btns = append(btns, driveEntryButton(s, f, full))
	}

	rows := driveRows(btns)
	var nav []tgbotapi.InlineKeyboardButton
	if strings.Trim(relPath, "/") != "" {
		nav = append(nav, parentButton(s, relPath, "Naik"), tgbotapi.NewInlineKeyboardButtonData("Awal", "dr:h"))
	}
	nav = append(nav, tgbotapi.NewInlineKeyboardButtonData("Tutup", "dr:x"))
	return tgbotapi.NewInlineKeyboardMarkup(append(rows, nav)...)
}

func buildSearchNavigationKeyboard(s *service.BotService, files []service.DriveFile) tgbotapi.InlineKeyboardMarkup {
	var btns []tgbotapi.InlineKeyboardButton
	for i, f := range files {
		if i >= maxDriveButtons {
			break
		}
		btns = append(btns, driveEntryButton(s, f, f.Path))
	}
	rows := driveRows(btns)
	return tgbotapi.NewInlineKeyboardMarkup(append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Awal", "dr:h"),
		tgbotapi.NewInlineKeyboardButtonData("Tutup", "dr:x")))...)
}

func buildFileInfoKeyboard(s *service.BotService, relPath string, cloudLink string) tgbotapi.InlineKeyboardMarkup {
	var rows [][]tgbotapi.InlineKeyboardButton
	if strings.HasPrefix(cloudLink, "http://") || strings.HasPrefix(cloudLink, "https://") {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonURL("Buka link", cloudLink)))
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		parentButton(s, relPath, "Kembali"),
		tgbotapi.NewInlineKeyboardButtonData("Tutup", "dr:x")))
	return tgbotapi.NewInlineKeyboardMarkup(rows...)
}
