package basic

import (
	"fmt"
	"strings"

	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

// HandleNotify registers (or clears with "off") a webhook URL that gets a POST
// whenever one of the user's tasks reaches a terminal state.
func HandleNotify(s *service.BotService, m *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(m.From.ID)
	if m.From == nil {
		return
	}
	arg := strings.TrimSpace(args)
	if arg == "" {
		notifyReply(s, m, i18n.Pick(lang, "🔔 WEBHOOK NOTIFIKASI\n\nGunakan: /notify <webhook_url>\nHapus: /notify off\n\nWebhook akan menerima POST JSON saat task Anda selesai/gagal.", "🔔 NOTIFICATION WEBHOOK\n\nUsage: /notify <webhook_url>\nRemove: /notify off\n\nThe webhook gets a POST with JSON when one of your tasks completes or fails."))
		return
	}

	if strings.EqualFold(arg, "off") {
		n := s.SetUserNotify(m.From.ID, "")
		notifyReply(s, m, fmt.Sprintf(i18n.Pick(lang, "🔕 Webhook notifikasi dinonaktifkan (%d task aktif)", "🔕 Webhook removed (%d active tasks)"), n))
		return
	}

	if !service.ValidNotifyURL(arg) {
		notifyReply(s, m, i18n.Pick(lang, "❌ URL tidak valid, harus http/https", "❌ Invalid URL, it must be http/https"))
		return
	}

	n := s.SetUserNotify(m.From.ID, arg)
	text := fmt.Sprintf(i18n.Pick(lang, "✅ Webhook disimpan untuk %d task aktif\n\nURL: `%s`\nWebhook akan menerima POST JSON saat task selesai/gagal\\.", "✅ Webhook saved for %d active tasks\n\nURL: `%s`\nIt gets a POST with JSON when a task completes or fails\\."),
		n, utils.EscapeMarkdownV2Code(arg))
	detail := tgbotapi.NewMessage(m.Chat.ID, text)
	detail.ParseMode = tgbotapi.ModeMarkdownV2
	_, _ = s.Send(detail)
}

func notifyReply(s *service.BotService, m *tgbotapi.Message, text string) {
	_, _ = s.Send(tgbotapi.NewMessage(m.Chat.ID, text))
}
