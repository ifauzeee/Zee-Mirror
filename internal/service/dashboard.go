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

	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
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

	lang := s.dashboardLanguage(chatID, tasks)
	text := s.buildStatusDashboardText(lang, tasks, batches, page)
	keyboard := buildNavigationKeyboard(lang, page, totalPages)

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
	text := GetStatusHeader(lang)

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
				i18n.Pick(lang, "📈 <b>Progres:</b> <code>%.1f%%</code> (%d/%d)\n", "📈 <b>Progress:</b> <code>%.1f%%</code> (%d/%d)\n")+
				i18n.Pick(lang, "🚫 <b>Batalkan:</b> /cancel_%s\n\n", "🚫 <b>Cancel:</b> /cancel_%s\n\n"),
				batchID,
				emoji,
				html.EscapeString(i18n.T(lang, string(batch.Status))),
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
		text += fmt.Sprintf(i18n.Pick(lang, "📄 <b>Halaman:</b> %d/%d • ", "📄 <b>Page:</b> %d/%d • "), page+1, totalPages)
	}

	if len(batches) > 0 {
		text += fmt.Sprintf(i18n.Pick(lang, "<i>Aktif: %d batch, %d task biasa</i>", "<i>Active: %d batches, %d regular tasks</i>"), len(batches), len(tasks))
	} else {
		text += fmt.Sprintf(i18n.Pick(lang, "<i>Total: %d task aktif</i>", "<i>Total: %d active tasks</i>"), len(tasks))
	}

	return text
}

func buildNavigationKeyboard(lang string, page, totalPages int) tgbotapi.InlineKeyboardMarkup {
	var row []tgbotapi.InlineKeyboardButton
	if page > 0 {
		row = append(row, tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Sebelumnya", "Previous"), fmt.Sprintf("dashboard:page:%d", page-1)))
	}
	row = append(row, tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Perbarui", "Refresh"), "refresh_status"))
	if page+1 < totalPages {
		row = append(row, tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Berikutnya", "Next"), fmt.Sprintf("dashboard:page:%d", page+1)))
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
