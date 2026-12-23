package service

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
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

	text := fmt.Sprintf(`🚨 *ALERT: %s*

%s %s

📝 *Details:*
%s

⏰ *Time:* %s`,
		utils.EscapeMarkdownV2(title),
		alertType,
		utils.EscapeMarkdownV2(title),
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

func (n *NotificationService) AlertDiskUsage(usage float64, path string) {
	if usage < alertThreshold || !n.due("disk") {
		return
	}
	n.SendAlert("💾", "High Disk Usage", fmt.Sprintf("Disk usage at %.1f%% on %s\n\nPlease free up some space to prevent download failures.", usage, path))
}

func (n *NotificationService) AlertMemoryUsage(usage float64) {
	if usage < alertThreshold || !n.due("memory") {
		return
	}
	n.SendAlert("🖥️", "System Health Warning", fmt.Sprintf("Memory usage at %.1f%%", usage))
}

func (s *BotService) HandleSetAlertChannel(message *tgbotapi.Message, args string) {
	if message.From.ID != s.Config.OwnerID {
		s.Reply(message, "❌ *Akses Ditolak*\nHanya Owner yang bisa menggunakan perintah ini\\.")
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
		s.Reply(message, "❌ *Gagal menyimpan channel\\.* Coba lagi\\.")
		return
	}
	if s.Notifications != nil {
		s.Notifications.SetAlertChannel(channelID)
	}

	s.Reply(message, fmt.Sprintf("✅ *Alert Channel Set*\n\nChannel ID: `%d`\n\nSemua alert akan dikirim ke channel ini\\.", channelID))
}
