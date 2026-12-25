package service

import (
	"log/slog"
	"os"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/organizer"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

func (s *BotService) updateTaskStatus(task *Task) {
	snapshot := task.GetSnapshot()
	if snapshot.NotifyURL != "" && (snapshot.Status == StatusCompleted || snapshot.Status == StatusFailed) { // OnCancel reports cancelled tasks
		go s.notifyTaskWebhook(snapshot)
	}
	if snapshot.ChatID == 0 { // created from the web dashboard/API: nobody to message on Telegram
		return
	}
	if snapshot.Status != StatusCompleted && snapshot.Status != StatusFailed && snapshot.Status != StatusCancelled {
		s.UpdateSharedDashboardNonBlocking(snapshot.ChatID, false, true)
		return
	}

	s.UpdateSharedDashboard(snapshot.ChatID, false)

	// Terminal status replaces the queued notice: remove the old message.
	if snapshot.QueueMessageID != 0 {
		_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(snapshot.ChatID, snapshot.QueueMessageID))
		task.Update(func() { task.QueueMessageID = 0 })
	}

	lang := s.GetUserLanguage(snapshot.UserID)
	text := buildTaskStatusText(lang, snapshot)

	if snapshot.Status == StatusCompleted && organizer.IsVideoFile(snapshot.FileName) && snapshot.LocalPath != "" {
		var existingID int
		task.Read(func() {
			existingID = task.ResultMessageID
		})

		if existingID == 0 {
			if s.sendVideoWithThumbnail(task, text) {
				return
			}
		}
	}

	slog.Debug("Sending final task message", "task_id", task.ID, "status", snapshot.Status)
	s.sendFinalMessage(task, text)
}

func (s *BotService) sendVideoWithThumbnail(task *Task, text string) bool {
	snapshot := task.GetSnapshot()
	if thumb, err := GenerateThumbnail(task.Ctx, snapshot.LocalPath, s.TaskManager.DownloadDir, 1280); err == nil {
		photo := tgbotapi.NewPhoto(snapshot.ChatID, tgbotapi.FilePath(thumb))
		photo.Caption = text
		photo.ParseMode = MarkdownV2
		if keyboard := s.buildCompletionKeyboard(s.GetUserLanguage(snapshot.UserID), snapshot); keyboard != nil {
			photo.ReplyMarkup = *keyboard
		}
		sentMsg, sendErr := s.Send(photo)
		if sendErr == nil {
			task.Update(func() {
				task.ResultMessageID = sentMsg.MessageID
			})
			slog.Info("Captured result video message ID", "message_id", sentMsg.MessageID, "task_id", task.ID)
			_ = os.Remove(thumb)
			return true
		}
		slog.Error("Failed to send video with thumbnail", "error", sendErr, "task_id", task.ID)
		_ = os.Remove(thumb)
	}
	return false
}

func (s *BotService) buildCompletionKeyboard(lang string, snapshot domain.TaskSnapshot) *tgbotapi.InlineKeyboardMarkup {
	if snapshot.Status != StatusCompleted || (snapshot.RemoteURL == "" && snapshot.IndexURL == "") {
		return nil
	}

	var buttons []tgbotapi.InlineKeyboardButton
	if snapshot.RemoteURL != "" {
		buttons = append(buttons, tgbotapi.NewInlineKeyboardButtonURL(i18n.Pick(lang, "☁️ Link Cloud", "☁️ Cloud Link"), snapshot.RemoteURL))
	}
	indexURL := snapshot.IndexURL
	if indexURL == "" && s.Config.IndexURL != "" {
		indexURL = utils.IndexLink(s.Config.IndexURL, s.Config.Dest(), snapshot.RemotePath)
	}
	if indexURL != "" {
		buttons = append(buttons, tgbotapi.NewInlineKeyboardButtonURL(i18n.Pick(lang, "🌐 Link Index", "🌐 Index Link"), indexURL))
	}

	keyboard := tgbotapi.NewInlineKeyboardMarkup(buttons)
	return &keyboard
}

func (s *BotService) sendFinalMessage(task *Task, text string) {
	snapshot := task.GetSnapshot()

	var msgID int
	task.Read(func() {
		msgID = task.ResultMessageID
	})

	keyboard := s.buildCompletionKeyboard(s.GetUserLanguage(snapshot.UserID), snapshot)

	if msgID != 0 {
		if keyboard != nil {
			editMarkup := tgbotapi.NewEditMessageReplyMarkup(snapshot.ChatID, msgID, *keyboard)
			if _, err := s.Send(editMarkup); err != nil {
				slog.Debug("Failed to add keyboard to existing message", "taskID", task.ID, "error", err)
			}
		}

		editCaption := tgbotapi.NewEditMessageCaption(snapshot.ChatID, msgID, text)
		editCaption.ParseMode = MarkdownV2

		if _, err := s.Send(editCaption); err == nil {
			return
		}

		editText := tgbotapi.NewEditMessageText(snapshot.ChatID, msgID, text)
		editText.ParseMode = MarkdownV2

		if _, err := s.Send(editText); err == nil {
			return
		}

		slog.Warn("Failed to edit existing message, sending new one", "taskID", task.ID, "msgID", msgID)
	}

	msg := tgbotapi.NewMessage(snapshot.ChatID, text)
	msg.ParseMode = MarkdownV2
	if keyboard != nil {
		msg.ReplyMarkup = *keyboard
	}

	if sentMsg, err := s.Send(msg); err == nil {
		task.Update(func() {
			task.ResultMessageID = sentMsg.MessageID
		})
		slog.Info("Captured result final message ID", "message_id", sentMsg.MessageID, "task_id", task.ID)
	} else {
		slog.Error("Failed to send final task message", "error", err, "task_id", task.ID, "chatID", snapshot.ChatID)
	}
}
