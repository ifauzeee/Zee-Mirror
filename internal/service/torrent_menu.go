package service

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
	"github.com/google/uuid"
)

func (s *BotService) ShowTorrentSelectionMenu(message *tgbotapi.Message, url, name string, zip, unzip bool, password string, replyID int) {
	sessionID := s.CreateTorrentSession(url, name, zip, unzip, password, message.Chat.ID, message.MessageID, replyID, message.From.ID)

	lang := s.GetUserLanguage(message.From.ID)
	text := i18n.T(lang, "torrent_menu_text")

	msg := tgbotapi.NewMessage(message.Chat.ID, text)
	msg.ParseMode = MarkdownV2
	msg.ReplyMarkup = torrentMenuKeyboard(lang, sessionID)

	sentMsg, err := s.Send(msg)
	if err != nil {
		slog.Error("Failed to send torrent selection menu", "error", err)
		return
	}

	s.TaskManager.Mu.Lock()
	if session, exists := s.TaskManager.TorrentSessions[sessionID]; exists {
		session.MessageID = sentMsg.MessageID
	}
	s.TaskManager.Mu.Unlock()

	slog.Info("Torrent selection menu shown", "sessionID", sessionID, "url", url)
}

func (s *BotService) CreateTorrentSession(url, name string, zip, unzip bool, password string, chatID int64, msgID, replyID int, userID int64) string {
	sessionID := uuid.New().String()[:12]

	s.TaskManager.Mu.Lock()
	defer s.TaskManager.Mu.Unlock()

	s.TaskManager.TorrentSessions[sessionID] = &TorrentSession{
		CreatedAt:     time.Now(),
		URL:           url,
		FileName:      name,
		Zip:           zip,
		Unzip:         unzip,
		Password:      password,
		SelectedFiles: nil,
		ChatID:        chatID,
		MessageID:     msgID,
		ReplyID:       replyID,
		UserID:        userID,
		IsFetching:    true,
	}

	go s.FetchTorrentMetadataBackground(sessionID)

	return sessionID
}

func torrentTask(session *TorrentSession, url, fileName string, messageID int) NewTask {
	return NewTask{
		Type: TypeTorrent, URL: url, FileName: fileName,
		Zip: session.Zip, Unzip: session.Unzip, Password: session.Password,
		ChatID: session.ChatID, MessageID: messageID, ReplyID: session.ReplyID, UserID: session.UserID,
	}
}

func (s *BotService) HandleTorrentSelectionCallback(callback *tgbotapi.CallbackQuery, parts []string) {
	lang := s.GetUserLanguage(callback.From.ID)
	if len(parts) < 3 {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "❌ Sesi tidak valid", "❌ Invalid session")))
		return
	}

	action := parts[1]
	sessionID := parts[2]

	s.TaskManager.Mu.Lock()
	session, exists := s.TaskManager.TorrentSessions[sessionID]
	if !exists {
		s.TaskManager.Mu.Unlock()
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "❌ Sesi tidak ditemukan atau sudah kedaluwarsa", "❌ This session was not found or has expired")))
		return
	}

	switch action {
	case "all":
		delete(s.TaskManager.TorrentSessions, sessionID)
		s.TaskManager.Mu.Unlock()

		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "✅ Memulai download semua file...", "✅ Downloading all files...")))

		_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(callback.Message.Chat.ID, callback.Message.MessageID))

		confirmMsg := tgbotapi.NewMessage(callback.Message.Chat.ID, i18n.Pick(lang, "✅ *Download dimulai*\n\nMendownload semua file dalam torrent\\.\\.\\.", "✅ *Download started*\n\nDownloading all files of the torrent\\.\\.\\."))
		confirmMsg.ParseMode = MarkdownV2
		sentMsg, _ := s.Send(confirmMsg)
		statusMsgID := sentMsg.MessageID

		fileName := session.FileName
		if fileName == "" {
			fileName = utils.GetFileNameFromURL(session.URL)
			if fileName == "unknown_file" {
				fileName = "torrent_download"
			}
		}

		task, err := s.TaskManager.CreateTask(torrentTask(session, session.URL, fileName, statusMsgID))
		if err != nil {
			s.HandleCreateTaskError(session.ChatID, statusMsgID, session.UserID, err)
			return
		}
		s.UpdateSharedDashboard(session.ChatID, true)
		s.HandleAutoDelete(task)
		slog.Info("Torrent task created (all files)", "taskID", task.ID, "url", session.URL)

	case "browse", "page":
		offset := 0
		if len(parts) >= 4 {
			_, _ = fmt.Sscanf(parts[3], "%d", &offset)
		}

		if session.IsFetching {
			s.TaskManager.Mu.Unlock()
			_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "⏳ Masih mengambil metadata...", "⏳ Still loading the file list...")))
			return
		}

		if len(session.Files) == 0 {
			s.TaskManager.Mu.Unlock()
			_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "❌ Gagal mendapatkan daftar file", "❌ Could not get the file list")))
			return
		}

		s.TaskManager.Mu.Unlock()
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, ""))
		s.ShowTorrentBrowseMenu(callback, sessionID, offset)

	case "toggle":
		if len(parts) < 5 {
			s.TaskManager.Mu.Unlock()
			return
		}

		fileIdx := 0
		offset := 0
		_, _ = fmt.Sscanf(parts[3], "%d", &fileIdx)
		_, _ = fmt.Sscanf(parts[4], "%d", &offset)

		found := false
		for i, idx := range session.SelectedFiles {
			if idx == fileIdx {
				session.SelectedFiles = append(session.SelectedFiles[:i], session.SelectedFiles[i+1:]...)
				found = true
				break
			}
		}
		if !found {
			session.SelectedFiles = append(session.SelectedFiles, fileIdx)
		}

		s.TaskManager.Mu.Unlock()
		s.ShowTorrentBrowseMenu(callback, sessionID, offset)
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "🔄 Pilihan diperbarui", "🔄 Selection updated")))

	case "start_sel":
		selected := session.SelectedFiles
		if len(selected) == 0 {
			s.TaskManager.Mu.Unlock()
			_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "⚠️ Pilih minimal satu file!", "⚠️ Choose at least one file!")))
			return
		}
		s.TaskManager.Mu.Unlock()
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "✅ Memulai download...", "✅ Starting the download...")))
		_ = s.StartTorrentWithSelectedFiles(sessionID, selected)

	case "back":
		s.TaskManager.Mu.Unlock()

		text := i18n.T(lang, "torrent_menu_text")

		edit := tgbotapi.NewEditMessageText(callback.Message.Chat.ID, callback.Message.MessageID, text)
		edit.ParseMode = MarkdownV2
		keyboard := torrentMenuKeyboard(lang, sessionID)
		edit.ReplyMarkup = &keyboard
		_, _ = s.Send(edit)

	case "cancel":
		delete(s.TaskManager.TorrentSessions, sessionID)
		s.TaskManager.Mu.Unlock()

		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "❌ Dibatalkan", "❌ Cancelled")))

		deleteMsg := tgbotapi.NewDeleteMessage(callback.Message.Chat.ID, callback.Message.MessageID)
		_, _ = s.Bot.Request(deleteMsg)

		slog.Info("Torrent session cancelled", "sessionID", sessionID)

	default:
		s.TaskManager.Mu.Unlock()
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "❌ Aksi tidak valid", "❌ Unknown action")))
	}
}

func (s *BotService) ShowTorrentBrowseMenu(callback *tgbotapi.CallbackQuery, sessionID string, offset int) {
	s.TaskManager.Mu.RLock()
	session, exists := s.TaskManager.TorrentSessions[sessionID]
	if !exists {
		s.TaskManager.Mu.RUnlock()
		return
	}

	files := session.Files
	selected := slices.Clone(session.SelectedFiles)
	s.TaskManager.Mu.RUnlock()

	lang := s.GetUserLanguage(callback.From.ID)
	text := i18n.T(lang, "torrent_browse_title", len(files))

	edit := tgbotapi.NewEditMessageText(callback.Message.Chat.ID, callback.Message.MessageID, text)
	edit.ParseMode = MarkdownV2
	keyboard := torrentBrowseKeyboard(lang, sessionID, files, selected, offset)
	edit.ReplyMarkup = &keyboard

	_, _ = s.Bot.Request(edit)
}

func torrentMenuKeyboard(lang, sessionID string) tgbotapi.InlineKeyboardMarkup {
	btn := tgbotapi.NewInlineKeyboardButtonData
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(btn(i18n.T(lang, "torrent_select_all"), "torrent_sel:all:"+sessionID)),
		tgbotapi.NewInlineKeyboardRow(btn(i18n.Pick(lang, "📂 Pilih File", "📂 Choose Files"), "torrent_sel:browse:"+sessionID)),
		tgbotapi.NewInlineKeyboardRow(btn(i18n.T(lang, "torrent_cancel"), "torrent_sel:cancel:"+sessionID)),
	)
}

func torrentBrowseKeyboard(lang, sessionID string, files []domain.TorrentFile, selected []int, offset int) tgbotapi.InlineKeyboardMarkup {
	const pageSize = 8
	btn := tgbotapi.NewInlineKeyboardButtonData
	offset = max(0, min(offset, len(files)-1))
	end := min(offset+pageSize, len(files))

	var rows [][]tgbotapi.InlineKeyboardButton
	for _, f := range files[offset:end] {
		mark := "⬜"
		if slices.Contains(selected, f.Index) {
			mark = "✅"
		}
		label := fmt.Sprintf("%s %s (%s)", mark, strings.ToValidUTF8(utils.TruncateString(f.Name, 40), ""), utils.FormatBytes(f.Size))
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(btn(label, fmt.Sprintf("torrent_sel:toggle:%s:%d:%d", sessionID, f.Index, offset))))
	}

	var nav []tgbotapi.InlineKeyboardButton
	if offset > 0 {
		nav = append(nav, btn("⬅️", fmt.Sprintf("torrent_sel:page:%s:%d", sessionID, max(0, offset-pageSize))))
	}
	if end < len(files) {
		nav = append(nav, btn("➡️", fmt.Sprintf("torrent_sel:page:%s:%d", sessionID, end)))
	}
	if len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows,
		tgbotapi.NewInlineKeyboardRow(btn(i18n.T(lang, "torrent_start_selected"), "torrent_sel:start_sel:"+sessionID)),
		tgbotapi.NewInlineKeyboardRow(btn("🔙", "torrent_sel:back:"+sessionID), btn(i18n.T(lang, "torrent_cancel"), "torrent_sel:cancel:"+sessionID)),
	)
	return tgbotapi.NewInlineKeyboardMarkup(rows...)
}

func (s *BotService) StartTorrentWithSelectedFiles(sessionID string, selectedFiles []int) error {
	s.TaskManager.Mu.Lock()
	session, exists := s.TaskManager.TorrentSessions[sessionID]
	if !exists {
		s.TaskManager.Mu.Unlock()
		return fmt.Errorf("%w: session not found", domain.ErrNotFound)
	}

	delete(s.TaskManager.TorrentSessions, sessionID)
	s.TaskManager.Mu.Unlock()

	lang := s.GetUserLanguage(session.UserID)
	url := session.URL
	if len(selectedFiles) > 0 {
		selectFileStr := ""
		for i, idx := range selectedFiles {
			if i > 0 {
				selectFileStr += ","
			}
			selectFileStr += fmt.Sprintf("%d", idx)
		}
		url = url + "#select=" + selectFileStr
	}

	fileName := session.FileName
	if fileName == "" {
		fileName = utils.GetFileNameFromURL(session.URL)
		if fileName == "unknown_file" {
			fileName = "torrent_download"
		}
	}

	_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(session.ChatID, session.MessageID))

	confirmText := fmt.Sprintf(i18n.Pick(lang, "✅ *Download dimulai*\n\nMendownload %d file yang dipilih\\.\\.\\.", "✅ *Download started*\n\nDownloading %d selected files\\.\\.\\."), len(selectedFiles))
	msg := tgbotapi.NewMessage(session.ChatID, confirmText)
	msg.ParseMode = MarkdownV2
	sentMsg, _ := s.Send(msg)

	task, err := s.TaskManager.CreateTask(torrentTask(session, url, fileName, sentMsg.MessageID))
	if err != nil {
		s.HandleCreateTaskError(session.ChatID, sentMsg.MessageID, session.UserID, err)
		return nil
	}
	s.UpdateSharedDashboard(session.ChatID, true)
	s.HandleAutoDelete(task)
	slog.Info("Torrent task created (selected files)", "taskID", task.ID, "selectedFiles", selectedFiles)

	return nil
}
