package basic

import (
	"fmt"
	"strings"
	"time"
	"zee-mirror/internal/service"
	"zee-mirror/internal/userbot"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

func HandleJoin(s *service.BotService, m *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(m.From.ID)
	if !s.IsOwner(m.From.ID) { // it is the owner's personal account that joins
		s.Reply(m, service.GetErrorMessage(i18n.Pick(lang, "AKSES DITOLAK", "ACCESS DENIED"), i18n.Pick(lang, "Hanya Owner yang bisa menggunakan perintah ini\\.", "Only the Owner can use this command\\.")))
		return
	}
	if args == "" {
		reply := tgbotapi.NewMessage(m.Chat.ID, i18n.Pick(lang, "⚠️ *Format Salah*\n\nGunakan: `/join <link undangan>`\nContoh: `/join https://t.me/+AbCdEf123`", "⚠️ *Wrong Format*\n\nUsage: `/join <invite link>`\nExample: `/join https://t.me/+AbCdEf123`"))
		reply.ParseMode = tgbotapi.ModeMarkdownV2
		_, _ = s.Send(reply)
		return
	}

	var hash string
	switch {
	case strings.Contains(args, "+"):
		parts := strings.Split(args, "+")
		if len(parts) > 1 {
			hash = parts[1]
		}
	case strings.Contains(args, "joinchat/"):
		parts := strings.Split(args, "joinchat/")
		if len(parts) > 1 {
			hash = parts[1]
		}
	default:
		hash = args
	}

	hash = strings.TrimSpace(hash)
	hash = strings.Split(hash, "?")[0]
	hash = strings.Split(hash, "/")[0]

	if hash == "" {
		msg := tgbotapi.NewMessage(m.Chat.ID, i18n.Pick(lang, "❌ *Error:* Kode undangan tidak ditemukan di link", "❌ *Error:* There is no invite code in this link"))
		msg.ParseMode = tgbotapi.ModeMarkdownV2
		msg.ReplyParameters.MessageID = m.MessageID
		if sent, err := s.Send(msg); err == nil {
			s.AutoDeleteMessage(m.Chat.ID, sent.MessageID, 30*time.Second)
		}
		return
	}

	msg := tgbotapi.NewMessage(m.Chat.ID, fmt.Sprintf(i18n.Pick(lang, "🔄 *Mencoba bergabung ke channel\\.\\.\\.*\nHash: `%s`", "🔄 *Joining the channel\\.\\.\\.*\nHash: `%s`"), hash))
	msg.ParseMode = tgbotapi.ModeMarkdownV2
	sentMsg, err := s.Send(msg)
	if err != nil {
		msg = tgbotapi.NewMessage(m.Chat.ID, fmt.Sprintf(i18n.Pick(lang, "🔄 Mencoba bergabung ke channel...\nHash: %s", "🔄 Joining the channel...\nHash: %s"), hash))
		sentMsg, _ = s.Send(msg)
	}

	ub := userbot.GetInstance(s.Config)
	result, err := ub.JoinChat(hash)

	text := ""
	if err != nil {
		if strings.Contains(err.Error(), "USER_ALREADY_PARTICIPANT") {
			text = i18n.Pick(lang, "✅ *Sudah Bergabung\\!* Bot sudah ada di dalam channel tersebut\\.", "✅ *Already joined\\!* The bot is already in this channel\\.")
		} else {
			text = fmt.Sprintf(i18n.Pick(lang, "❌ *Gagal Bergabung*\nError: `%s`", "❌ *Could not join*\nError: `%s`"), utils.EscapeMarkdownV2(err.Error()))
		}
	} else {
		if result == "Already joined" {
			text = i18n.Pick(lang, "✅ *Sudah Bergabung\\!* Bot sudah ada di dalam channel tersebut\\.", "✅ *Already joined\\!* The bot is already in this channel\\.")
		} else {
			text = fmt.Sprintf(i18n.Pick(lang, "✅ *Berhasil bergabung:* %s", "✅ *Joined:* %s"), utils.EscapeMarkdownV2(result))
		}
	}

	if sentMsg.MessageID != 0 {
		edit := tgbotapi.NewEditMessageText(m.Chat.ID, sentMsg.MessageID, text)
		edit.ParseMode = tgbotapi.ModeMarkdownV2
		_, _ = s.Send(edit)
	} else {
		finalMsg := tgbotapi.NewMessage(m.Chat.ID, text)
		finalMsg.ParseMode = tgbotapi.ModeMarkdownV2
		_, _ = s.Send(finalMsg)
	}
}
