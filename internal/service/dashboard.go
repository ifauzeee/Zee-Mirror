package service

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

var lastStatusText = make(map[int64]string)
var sendMsgMu sync.Mutex

func (s *BotService) HandleStatus(message *tgbotapi.Message) {
	s.chatUser.Store(message.Chat.ID, message.From.ID)
	s.UpdateSharedDashboard(message.Chat.ID, true)
}

func (s *BotService) UpdateSharedDashboard(chatID int64, forceNew bool) {
	s.UpdateSharedDashboardNonBlocking(chatID, forceNew, false)
}

// visibleTasks returns what this chat may see: admins see everything in their private chat, other users
// their own tasks, and a group the tasks that were started in it.
func (s *BotService) visibleTasks(chatID int64) (tasks []*Task, batches []*BatchTask) {
	all := chatID > 0 && s.IsAdmin(chatID)
	visible := func(taskChat, taskUser int64) bool {
		if chatID > 0 {
			return all || taskUser == chatID
		}
		return taskChat == chatID
	}

	for _, t := range s.TaskManager.GetActiveTasks() {
		if visible(t.ChatID, t.UserID) {
			tasks = append(tasks, t)
		}
	}
	s.BatchManager.Mu.RLock()
	defer s.BatchManager.Mu.RUnlock()
	for _, b := range s.BatchManager.Batches {
		b.Mu.RLock()
		active := !isTerminalStatus(b.Status)
		b.Mu.RUnlock()
		if active && visible(b.ChatID, b.UserID) {
			batches = append(batches, b)
		}
	}
	return tasks, batches
}

// dashboardLanguage is the language of the user, or in a group of the last user who opened the status.
func (s *BotService) dashboardLanguage(chatID int64, tasks []*Task) string {
	if user, ok := s.chatUser.Load(chatID); ok {
		return s.GetUserLanguage(user.(int64))
	}
	if chatID < 0 && len(tasks) > 0 {
		return s.GetUserLanguage(tasks[len(tasks)-1].UserID)
	}
	return s.GetUserLanguage(chatID)
}

func dashboardKey(chatID int64) string {
	return fmt.Sprintf("dashboard_msg_%d", chatID)
}

// lastDashboard returns the ID of the current status message in the chat, or 0.
func (s *BotService) lastDashboard(chatID int64) int {
	s.TaskManager.Mu.RLock()
	id := s.TaskManager.LastStatusMsg[chatID]
	s.TaskManager.Mu.RUnlock()
	if id != 0 {
		return id
	}
	if val, err := s.SettingsRepo.Get(context.Background(), dashboardKey(chatID)); err == nil {
		id, _ = strconv.Atoi(val)
	}
	return id
}

func (s *BotService) removeDashboard(chatID int64) {
	id := s.lastDashboard(chatID)
	if id == 0 {
		return
	}
	tm := s.TaskManager
	tm.Mu.Lock()
	delete(tm.LastStatusMsg, chatID)
	delete(tm.LastDashUpdateAt, chatID)
	delete(tm.LastDashProgressSum, chatID)
	tm.Mu.Unlock()
	sendMsgMu.Lock()
	delete(lastStatusText, chatID)
	sendMsgMu.Unlock()

	_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(chatID, id))
	if err := s.SettingsRepo.Set(context.Background(), dashboardKey(chatID), ""); err != nil {
		slog.Warn("Failed to save the status message", "error", err, "chatID", chatID)
	}
}

func (s *BotService) UpdateSharedDashboardNonBlocking(chatID int64, forceNew bool, nonBlocking bool) {
	if chatID == 0 { // task created from the web dashboard/API: no Telegram chat to update
		return
	}
	tm := s.TaskManager
	if nonBlocking {
		if !tm.StatusMu.TryLock() {
			return
		}
	} else {
		tm.StatusMu.Lock()
	}

	tasks, batches := s.visibleTasks(chatID)
	totalTasks := len(tasks) + len(batches)
	if totalTasks == 0 {
		tm.StatusMu.Unlock()
		s.removeDashboard(chatID)
		if forceNew {
			msg := tgbotapi.NewMessage(chatID, i18n.T(s.dashboardLanguage(chatID, nil), "no_active_tasks"))
			msg.ParseMode = MarkdownV2
			sentMsg, err := s.Send(msg)
			if err != nil {
				slog.Error("Failed to send no_active_tasks message", "error", err, "chatID", chatID)
			} else {
				s.AutoDeleteMessage(chatID, sentMsg.MessageID, 30*time.Second)
			}
		}
		return
	}

	var currentProgressSum float64
	for _, t := range tasks {
		snapshot := t.GetSnapshot()
		currentProgressSum += snapshot.Progress
	}
	for _, b := range batches {
		b.Mu.RLock()
		currentProgressSum += b.Progress
		b.Mu.RUnlock()
	}

	totalPages := calculateTotalPages(totalTasks)
	now := time.Now()
	tm.Mu.Lock()
	lastUpdateAt := tm.LastDashUpdateAt[chatID]
	lastProgressSum := tm.LastDashProgressSum[chatID]
	lastCount := tm.LastTasksCount[chatID]

	// lastUpdateAt is in the future while Telegram asks the bot to wait.
	shouldUpdate := forceNew || !now.Before(lastUpdateAt) && (totalTasks != lastCount ||
		now.Sub(lastUpdateAt) >= 3*time.Second ||
		(currentProgressSum-lastProgressSum) >= 5.0 ||
		(lastProgressSum-currentProgressSum) >= 5.0)

	if !shouldUpdate {
		tm.Mu.Unlock()
		tm.StatusMu.Unlock()
		return
	}

	page := max(0, min(tm.StatusPages[chatID], totalPages-1))
	tm.StatusPages[chatID] = page
	tm.LastDashUpdateAt[chatID] = now
	tm.LastDashProgressSum[chatID] = currentProgressSum
	tm.LastTasksCount[chatID] = totalTasks
	tm.Mu.Unlock()

	text := s.buildStatusDashboardText(s.dashboardLanguage(chatID, tasks), tasks, batches, page)
	keyboard := buildNavigationKeyboard(page, totalPages)

	tm.StatusMu.Unlock()

	s.sendStatusMessage(chatID, text, keyboard, forceNew)
}

func (s *BotService) HandleRefreshStatusCallback(callback *tgbotapi.CallbackQuery) {
	s.chatUser.Store(callback.Message.Chat.ID, callback.From.ID)
	s.UpdateSharedDashboard(callback.Message.Chat.ID, false)
	lang := s.GetUserLanguage(callback.From.ID)
	callbackConfig := tgbotapi.NewCallback(callback.ID, i18n.T(lang, "dashboard_refreshed"))
	_, _ = s.Bot.Request(callbackConfig)
}

func calculateTotalPages(totalTasks int) int {
	return (totalTasks + 4) / 5
}

func (s *BotService) buildStatusDashboardText(lang string, tasks []*Task, batches []*BatchTask, page int) string {
	text := GetStatusHeader()

	allTasks := make([]interface{}, 0, len(tasks)+len(batches))
	for _, b := range batches {
		allTasks = append(allTasks, b)
	}
	for _, t := range tasks {
		allTasks = append(allTasks, t)
	}

	sort.Slice(allTasks, func(i, j int) bool {
		var timeI, timeJ time.Time

		if t, ok := allTasks[i].(*Task); ok {
			timeI = t.CreatedAt
		} else if b, ok := allTasks[i].(*BatchTask); ok {
			timeI = b.CreatedAt
		}

		if t, ok := allTasks[j].(*Task); ok {
			timeJ = t.CreatedAt
		} else if b, ok := allTasks[j].(*BatchTask); ok {
			timeJ = b.CreatedAt
		}

		return timeI.Before(timeJ)
	})

	totalTasks := len(allTasks)
	start := page * 5
	end := min(start+5, totalTasks)

	visibleItems := allTasks[start:end]
	for _, item := range visibleItems {
		if batch, ok := item.(*BatchTask); ok {
			batch.Mu.RLock()
			emoji := utils.StatusEmoji(string(batch.Status))
			batchID := html.EscapeString(batch.ID)
			text += fmt.Sprintf("📦 <b>Batch:</b> <code>%s</code> • %s <b>%s</b>\n"+
				"📈 <b>Progres:</b> <code>%.1f%%</code> (%d/%d)\n"+
				"🚫 <b>Cancel:</b> /cancel_%s\n\n",
				batchID,
				emoji,
				html.EscapeString(utils.FormatStatus(string(batch.Status))),
				batch.Progress,
				batch.Completed,
				len(batch.SubTasks),
				batchID,
			)
			batch.Mu.RUnlock()
		} else if task, ok := item.(*Task); ok {
			snapshot := task.GetSnapshot()
			text += FormatTaskProfessional(lang, snapshot) + "\n"
		}
	}

	totalPages := calculateTotalPages(totalTasks)
	text += CompactSeparator + "\n"
	if totalPages > 1 {
		text += fmt.Sprintf("📄 <b>Halaman:</b> %d/%d • ", page+1, totalPages)
	}

	if len(batches) > 0 {
		text += fmt.Sprintf("<i>Active: %d batches, %d regular tasks</i>", len(batches), len(tasks))
	} else {
		text += fmt.Sprintf("<i>Total: %d task aktif</i>", len(tasks))
	}

	return text
}

func buildNavigationKeyboard(page, totalPages int) tgbotapi.InlineKeyboardMarkup {
	var row []tgbotapi.InlineKeyboardButton
	if page > 0 {
		row = append(row, tgbotapi.NewInlineKeyboardButtonData("Sebelumnya", fmt.Sprintf("dashboard:page:%d", page-1)))
	}
	row = append(row, tgbotapi.NewInlineKeyboardButtonData("Refresh", "refresh_status"))
	if page+1 < totalPages {
		row = append(row, tgbotapi.NewInlineKeyboardButtonData("Berikutnya", fmt.Sprintf("dashboard:page:%d", page+1)))
	}
	return tgbotapi.NewInlineKeyboardMarkup(row)
}

// messageGone reports whether the message can never be edited again, so a new one is needed.
func messageGone(err error) bool {
	return strings.Contains(err.Error(), "message to edit not found") ||
		strings.Contains(err.Error(), "message can't be edited") ||
		strings.Contains(err.Error(), "MESSAGE_ID_INVALID")
}

func (s *BotService) sendStatusMessage(chatID int64, text string, keyboard tgbotapi.InlineKeyboardMarkup, forceNew bool) {
	sendMsgMu.Lock()
	defer sendMsgMu.Unlock()

	lastMsgID := s.lastDashboard(chatID)
	lastText, textExists := lastStatusText[chatID]

	if lastMsgID != 0 && forceNew {
		_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(chatID, lastMsgID))
		lastMsgID = 0
		delete(lastStatusText, chatID)
	}

	if lastMsgID != 0 {
		// Known again after a restart, so that the regular refresh includes this chat.
		s.TaskManager.Mu.Lock()
		s.TaskManager.LastStatusMsg[chatID] = lastMsgID
		s.TaskManager.Mu.Unlock()
		if textExists && lastText == text {
			return
		}

		slog.Debug("Editing dashboard message", "chatID", chatID, "msgID", lastMsgID, "text", text)
		editMsg := tgbotapi.NewEditMessageText(chatID, lastMsgID, text)
		editMsg.ParseMode = "HTML"
		editMsg.ReplyMarkup = &keyboard
		_, sendErr := s.Send(editMsg)
		if sendErr == nil {
			lastStatusText[chatID] = text
			return
		}
		if strings.Contains(sendErr.Error(), "message is not modified") {
			lastStatusText[chatID] = text
			return
		}
		var tgErr *tgbotapi.Error
		if errors.As(sendErr, &tgErr) && tgErr.RetryAfter > 0 {
			s.TaskManager.Mu.Lock()
			s.TaskManager.LastDashUpdateAt[chatID] = time.Now().Add(time.Duration(tgErr.RetryAfter) * time.Second)
			s.TaskManager.Mu.Unlock()
		}
		if !messageGone(sendErr) {
			slog.Warn("Failed to edit status message", "error", sendErr, "chatID", chatID)
			return
		}
	}

	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = "HTML"
	msg.ReplyMarkup = keyboard
	sentMsg, err := s.Send(msg)
	if err != nil {
		slog.Error("Failed to send status dashboard message", "error", err, "chatID", chatID, "text", utils.TruncateString(text, 500))
		return
	}
	s.TaskManager.Mu.Lock()
	s.TaskManager.LastStatusMsg[chatID] = sentMsg.MessageID
	s.TaskManager.Mu.Unlock()
	lastStatusText[chatID] = text

	if err := s.SettingsRepo.Set(context.Background(), dashboardKey(chatID), fmt.Sprintf("%d", sentMsg.MessageID)); err != nil {
		slog.Warn("Failed to save the status message", "error", err, "chatID", chatID)
	}
}

func (s *BotService) HandleCancel(message *tgbotapi.Message, args string) {
	if args == "" {
		s.Reply(message, GetErrorMessage("CANCEL ERROR", "Gunakan: /cancel <TaskID>\n\nLihat daftar task dengan /status"))
		return
	}

	taskID := args

	lang := s.GetUserLanguage(message.From.ID)
	denied := func() {
		s.Reply(message, GetErrorMessage("PERMISSION DENIED", i18n.T(lang, "not_task_owner")))
	}

	switch err := s.cancelTaskFor(message.From.ID, taskID); {
	case err == nil:
		s.Reply(message, GetSuccessMessage("TASK CANCELLED", fmt.Sprintf(i18n.T(lang, "task_cancelled"), taskID)))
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
		s.Reply(message, GetSuccessMessage("BATCH CANCELLED", fmt.Sprintf(i18n.T(lang, "batch_cancelled"), taskID)))
		s.UpdateSharedDashboard(message.Chat.ID, false)
		return
	}

	if owner, ok := s.BatchManager.subTaskOwner(taskID); ok && !s.canManage(message.From.ID, owner) {
		denied()
		return
	}
	if s.BatchManager.CancelSubTask(taskID) {
		s.Reply(message, GetSuccessMessage("SUB-TASK CANCELLED", fmt.Sprintf(i18n.T(lang, "sub_task_cancelled"), taskID)))
		s.UpdateSharedDashboard(message.Chat.ID, false)
		return
	}

	s.Reply(message, GetErrorMessage("NOT FOUND", fmt.Sprintf(i18n.T(lang, "task_not_found"), utils.EscapeMarkdownV2(taskID))))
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
		msg := tgbotapi.NewMessage(message.Chat.ID, GetErrorMessage("PERMISSION DENIED", i18n.T(lang, "admin_only")))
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
	msg := tgbotapi.NewMessage(message.Chat.ID, GetSuccessMessage("CANCEL ALL", fmt.Sprintf(i18n.T(lang, "all_tasks_cancelled"), count)))
	msg.ParseMode = MarkdownV2
	_, _ = s.Send(msg)
	s.UpdateSharedDashboard(message.Chat.ID, false)
}

func (s *BotService) HandleCancelCallback(callback *tgbotapi.CallbackQuery, taskID string) {
	if err := s.cancelTaskFor(callback.From.ID, taskID); err == nil {
		callbackConfig := tgbotapi.NewCallback(callback.ID, fmt.Sprintf("✅ Task %s dibatalkan", taskID))
		_, _ = s.Bot.Request(callbackConfig)
		s.UpdateSharedDashboard(callback.Message.Chat.ID, false)
	} else {
		callbackConfig := tgbotapi.NewCallback(callback.ID, "❌ Gagal membatalkan task")
		_, _ = s.Bot.Request(callbackConfig)
	}
}
