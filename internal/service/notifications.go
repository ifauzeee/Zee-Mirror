package service

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

const (
	alertThreshold = 90.0
	alertInterval  = 6 * time.Hour
)

type NotificationService struct {
	Bot            *tgbotapi.BotAPI
	lastAlert      map[string]time.Time
	AlertChannelID int64
	OwnerID        int64
	mu             sync.Mutex
}

func NewNotificationService(bot *tgbotapi.BotAPI, alertChannelID, ownerID int64) *NotificationService {
	return &NotificationService{
		Bot:            bot,
		AlertChannelID: alertChannelID,
		OwnerID:        ownerID,
		lastAlert:      make(map[string]time.Time),
	}
}

func (n *NotificationService) SetAlertChannel(channelID int64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.AlertChannelID = channelID
}

func (n *NotificationService) SendAlert(alertType, title, message string) {
	n.mu.Lock()
	targetID := n.AlertChannelID
	n.mu.Unlock()
	if targetID == 0 {
		targetID = n.OwnerID
	}

	if targetID == 0 {
		return
	}

	text := fmt.Sprintf("🚨 *%s* %s\n\n%s\n\n⏰ %s",
		utils.EscapeMarkdownV2(title),
		alertType,
		utils.EscapeMarkdownV2(message),
		utils.EscapeMarkdownV2(time.Now().Format("02 Jan 2006 15:04:05")),
	)

	msg := tgbotapi.NewMessage(targetID, text)
	msg.ParseMode = "MarkdownV2"
	if _, err := n.Bot.Send(msg); err != nil {
		slog.Error("Failed to send alert", "error", err, "targetID", targetID)
	}
}

// due reports whether this alert was not sent recently, and counts it as sent now.
func (n *NotificationService) due(alert string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if time.Since(n.lastAlert[alert]) < alertInterval {
		return false
	}
	n.lastAlert[alert] = time.Now()
	return true
}

func (n *NotificationService) AlertDiskUsage(lang string, usage float64, path string) {
	if usage < alertThreshold || !n.due("disk") {
		return
	}
	n.SendAlert("💾", i18n.Pick(lang, "Disk Hampir Penuh", "Disk Almost Full"), fmt.Sprintf(i18n.Pick(lang, "Disk terpakai %.1f%% di %s\n\nKosongkan sebagian ruang supaya download tidak gagal.", "Disk usage is %.1f%% on %s\n\nFree up some space so that downloads do not fail."), usage, path))
}

func (n *NotificationService) AlertMemoryUsage(lang string, usage float64) {
	if usage < alertThreshold || !n.due("memory") {
		return
	}
	n.SendAlert("🖥️", i18n.Pick(lang, "Memori Hampir Penuh", "Memory Almost Full"), fmt.Sprintf(i18n.Pick(lang, "Memori terpakai %.1f%%", "Memory usage is %.1f%%"), usage))
}

func (s *BotService) HandleSetAlertChannel(message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if message.From.ID != s.Config.OwnerID {
		s.Reply(message, i18n.Pick(lang, "❌ *Akses Ditolak*\nHanya Owner yang bisa menggunakan perintah ini\\.", "❌ *Access Denied*\nOnly the Owner can use this command\\."))
		return
	}

	channelID := message.Chat.ID

	if args != "" {
		var id int64
		if _, err := fmt.Sscanf(args, "%d", &id); err == nil {
			channelID = id
		}
	}

	if err := s.DB.Set(context.Background(), "alert_channel_id", fmt.Sprintf("%d", channelID)); err != nil {
		slog.Error("Failed to save the alert channel", "error", err)
		s.Reply(message, i18n.Pick(lang, "❌ *Gagal menyimpan channel\\.* Coba lagi\\.", "❌ *Could not save the channel\\.* Please try again\\."))
		return
	}
	if s.Notifications != nil {
		s.Notifications.SetAlertChannel(channelID)
	}

	s.Reply(message, fmt.Sprintf(i18n.Pick(lang, "✅ *Channel Peringatan Disimpan*\n\nID Channel: `%d`\n\nSemua peringatan akan dikirim ke channel ini\\.", "✅ *Alert Channel Saved*\n\nChannel ID: `%d`\n\nAll alerts are sent to this channel\\."), channelID))
}
