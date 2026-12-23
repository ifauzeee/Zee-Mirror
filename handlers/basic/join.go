package basic

import (
	"fmt"
	"strings"
	"time"
	"zee-mirror/internal/service"
	"zee-mirror/internal/userbot"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func HandleJoin(s *service.BotService, m *tgbotapi.Message, args string) {
	if !s.IsOwner(m.From.ID) { // it is the owner's personal account that joins
		s.Reply(m, service.GetErrorMessage("ACCESS DENIED", "Hanya Owner yang bisa menggunakan perintah ini\\."))
		return
	}
	if args == "" {
		reply := tgbotapi.NewMessage(m.Chat.ID, "⚠️ *Format Salah*\n\nGunakan: `/join <link invite>`\nContoh: `/join https://t.me/+FnboT0dqFiozNzA1`")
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
		msg := tgbotapi.NewMessage(m.Chat.ID, "❌ *Error:* Could not extract invite hash from link")
		msg.ParseMode = tgbotapi.ModeMarkdownV2
		msg.ReplyParameters.MessageID = m.MessageID
		if sent, err := s.Send(msg); err == nil {
			s.AutoDeleteMessage(m.Chat.ID, sent.MessageID, 30*time.Second)
		}
		return
	}

	msg := tgbotapi.NewMessage(m.Chat.ID, fmt.Sprintf("🔄 *Mencoba bergabung ke channel\\.\\.\\.*\nHash: `%s`", hash))
	msg.ParseMode = tgbotapi.ModeMarkdownV2
	sentMsg, err := s.Send(msg)
	if err != nil {
		msg = tgbotapi.NewMessage(m.Chat.ID, fmt.Sprintf("🔄 Mencoba bergabung ke channel...\nHash: %s", hash))
		sentMsg, _ = s.Send(msg)
	}

	ub := userbot.GetInstance(s.Config)
	result, err := ub.JoinChat(hash)

	text := ""
	if err != nil {
		if strings.Contains(err.Error(), "USER_ALREADY_PARTICIPANT") {
			text = "✅ *Sudah Bergabung\\!* Bot sudah ada di dalam channel tersebut\\."
		} else {
			text = fmt.Sprintf("❌ *Gagal Bergabung*\nError: `%s`", utils.EscapeMarkdownV2(err.Error()))
		}
	} else {
		if result == "Already joined" {
			text = "✅ *Sudah Bergabung\\!* Bot sudah ada di dalam channel tersebut\\."
		} else {
			text = fmt.Sprintf("✅ *Berhasil\\!* %s", utils.EscapeMarkdownV2(result))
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
