package service

import (
	"errors"
	"fmt"

	"zee-mirror/internal/domain"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

func (s *BotService) HandleCancel(message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if args == "" {
		s.Reply(message, GetErrorMessage(i18n.Pick(lang, "GAGAL MEMBATALKAN", "CANCEL ERROR"), i18n.Pick(lang, "Gunakan: `/cancel <TaskID>`\n\nLihat daftar task dengan /status", "Usage: `/cancel <TaskID>`\n\nSee your tasks with /status")))
		return
	}

	taskID := args

	denied := func() {
		s.Reply(message, GetErrorMessage(i18n.Pick(lang, "TIDAK DIIZINKAN", "PERMISSION DENIED"), i18n.T(lang, "not_task_owner")))
	}

	switch err := s.cancelTaskFor(message.From.ID, taskID); {
	case err == nil:
		s.Reply(message, GetSuccessMessage(i18n.Pick(lang, "TASK DIBATALKAN", "TASK CANCELLED"), fmt.Sprintf(i18n.T(lang, "task_cancelled"), taskID)))
		s.UpdateSharedDashboard(message.Chat.ID, false)
		return
	case errors.Is(err, domain.ErrUnauthorized):
		denied()
		return
	}

	bm := s.BatchManager
	bm.Mu.RLock()
	foundBatch := false
	var targetBatch *BatchTask
	for _, batch := range bm.Batches {
		if batch.ID == taskID {
			targetBatch = batch
			foundBatch = true
			break
		}
	}
	bm.Mu.RUnlock()

	if foundBatch {
		if !s.canManage(message.From.ID, targetBatch.UserID) {
			denied()
			return
		}
		targetBatch.Cancel()
		s.Reply(message, GetSuccessMessage(i18n.Pick(lang, "BATCH DIBATALKAN", "BATCH CANCELLED"), fmt.Sprintf(i18n.T(lang, "batch_cancelled"), taskID)))
		s.UpdateSharedDashboard(message.Chat.ID, false)
		return
	}

	if owner, ok := s.BatchManager.subTaskOwner(taskID); ok && !s.canManage(message.From.ID, owner) {
		denied()
		return
	}
	if s.BatchManager.CancelSubTask(taskID) {
		s.Reply(message, GetSuccessMessage(i18n.Pick(lang, "SUB-TASK DIBATALKAN", "SUB-TASK CANCELLED"), fmt.Sprintf(i18n.T(lang, "sub_task_cancelled"), taskID)))
		s.UpdateSharedDashboard(message.Chat.ID, false)
		return
	}

	s.Reply(message, GetErrorMessage(i18n.Pick(lang, "TIDAK DITEMUKAN", "NOT FOUND"), fmt.Sprintf(i18n.T(lang, "task_not_found"), utils.EscapeMarkdownV2(taskID))))
}

// cancelTaskFor cancels the task with this ID or GID if it belongs to the user or the user is an admin.
func (s *BotService) cancelTaskFor(userID int64, id string) error {
	task := s.TaskManager.GetTask(id)
	if task == nil {
		task = s.TaskManager.GetTaskByGID(id)
	}
	if task == nil {
		return domain.ErrNotFound
	}
	if !s.canManage(userID, task.UserID) {
		return domain.ErrUnauthorized
	}
	if !s.TaskManager.CancelTask(task.ID) {
		return domain.ErrNotFound
	}
	return nil
}

func (s *BotService) HandleCancelAll(message *tgbotapi.Message) {
	if !s.IsAdmin(message.From.ID) {
		lang := s.GetUserLanguage(message.From.ID)
		msg := tgbotapi.NewMessage(message.Chat.ID, GetErrorMessage(i18n.Pick(lang, "TIDAK DIIZINKAN", "PERMISSION DENIED"), i18n.T(lang, "admin_only")))
		msg.ParseMode = MarkdownV2
		_, _ = s.Send(msg)
		return
	}

	count := s.TaskManager.CancelAllTasks()

	s.BatchManager.Mu.RLock()
	var batchIDs []string
	for id := range s.BatchManager.Batches {
		batchIDs = append(batchIDs, id)
	}
	s.BatchManager.Mu.RUnlock()

	for _, id := range batchIDs {
		s.BatchManager.Mu.RLock()
		b, exists := s.BatchManager.Batches[id]
		s.BatchManager.Mu.RUnlock()
		if exists && b.Cancel() {
			count++
		}
	}

	lang := s.GetUserLanguage(message.From.ID)
	msg := tgbotapi.NewMessage(message.Chat.ID, GetSuccessMessage(i18n.Pick(lang, "BATALKAN SEMUA", "CANCEL ALL"), fmt.Sprintf(i18n.T(lang, "all_tasks_cancelled"), count)))
	msg.ParseMode = MarkdownV2
	_, _ = s.Send(msg)
	s.UpdateSharedDashboard(message.Chat.ID, false)
}

func (s *BotService) HandleCancelCallback(callback *tgbotapi.CallbackQuery, taskID string) {
	lang := s.GetUserLanguage(callback.From.ID)
	if err := s.cancelTaskFor(callback.From.ID, taskID); err == nil {
		callbackConfig := tgbotapi.NewCallback(callback.ID, fmt.Sprintf(i18n.Pick(lang, "✅ Task %s dibatalkan", "✅ Task %s cancelled"), taskID))
		_, _ = s.Bot.Request(callbackConfig)
		s.UpdateSharedDashboard(callback.Message.Chat.ID, false)
	} else {
		callbackConfig := tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "❌ Gagal membatalkan task", "❌ Could not cancel the task"))
		_, _ = s.Bot.Request(callbackConfig)
	}
}
