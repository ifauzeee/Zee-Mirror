package file

import (
	"fmt"
	"path"
	"strings"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

// Telegram allows at most 100 buttons per message and 64 bytes of callback
// data, so entries are capped and paths go through the bot's path cache.
const drivePageSize = 20

func pageCount(items int) int {
	return max(1, (items+drivePageSize-1)/drivePageSize)
}

// drivePage returns the entries on one page. A page that no longer exists shows the last one.
func drivePage(files []service.DriveFile, page int) []service.DriveFile {
	page = max(0, min(page, pageCount(len(files))-1))
	return files[page*drivePageSize : min((page+1)*drivePageSize, len(files))]
}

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

func buildDriveNavigationKeyboard(s *service.BotService, lang string, files []service.DriveFile, relPath string, page int) tgbotapi.InlineKeyboardMarkup {
	var btns []tgbotapi.InlineKeyboardButton
	for _, f := range drivePage(files, page) {
		full := f.Name
		if rel := strings.TrimSuffix(relPath, "/"); rel != "" {
			full = rel + "/" + f.Name
		}
		btns = append(btns, driveEntryButton(s, f, full))
	}

	rows := driveRows(btns)
	if pages := pageCount(len(files)); pages > 1 {
		page = max(0, min(page, pages-1))
		id := s.StorePath(relPath)
		button := func(label string, page int) tgbotapi.InlineKeyboardButton {
			return tgbotapi.NewInlineKeyboardButtonData(label, fmt.Sprintf("dr:p:%d:id:%s", page, id))
		}
		var pager []tgbotapi.InlineKeyboardButton
		if page > 0 {
			pager = append(pager, button(i18n.Pick(lang, "Sebelumnya", "Previous"), page-1))
		}
		if page < pages-1 {
			pager = append(pager, button(i18n.Pick(lang, "Berikutnya", "Next"), page+1))
		}
		rows = append(rows, pager)
	}
	var nav []tgbotapi.InlineKeyboardButton
	if strings.Trim(relPath, "/") != "" {
		nav = append(nav, parentButton(s, relPath, i18n.Pick(lang, "Naik", "Up")), tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Awal", "Home"), "dr:h"))
	} else {
		nav = append(nav, tgbotapi.NewInlineKeyboardButtonData("Menu", "dashboard:back"))
	}
	nav = append(nav, tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Tutup", "Close"), "dr:x"))
	return tgbotapi.NewInlineKeyboardMarkup(append(rows, nav)...)
}

func buildSearchNavigationKeyboard(s *service.BotService, lang string, files []service.DriveFile) tgbotapi.InlineKeyboardMarkup {
	var btns []tgbotapi.InlineKeyboardButton
	for _, f := range drivePage(files, 0) {
		btns = append(btns, driveEntryButton(s, f, f.Path))
	}
	rows := driveRows(btns)
	return tgbotapi.NewInlineKeyboardMarkup(append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Awal", "Home"), "dr:h"),
		tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Tutup", "Close"), "dr:x")))...)
}

func buildFileInfoKeyboard(s *service.BotService, lang, relPath, cloudLink string) tgbotapi.InlineKeyboardMarkup {
	var rows [][]tgbotapi.InlineKeyboardButton
	if strings.HasPrefix(cloudLink, "http://") || strings.HasPrefix(cloudLink, "https://") {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonURL(i18n.Pick(lang, "Buka link", "Open link"), cloudLink)))
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		parentButton(s, relPath, i18n.Pick(lang, "Kembali", "Back")),
		tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Tutup", "Close"), "dr:x")))
	return tgbotapi.NewInlineKeyboardMarkup(rows...)
}
