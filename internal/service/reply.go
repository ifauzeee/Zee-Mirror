package service

import (
	"log/slog"
	"regexp"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

var markdownEscapeRe = regexp.MustCompile("\\\\([_*\\[\\]()~`>#+\\-=|{}.!\\\\])")

// Send sends a message or edit. If Telegram cannot parse its MarkdownV2, it is sent again as plain text
// instead of being lost.
func (s *BotService) Send(c tgbotapi.Chattable) (tgbotapi.Message, error) {
	// The command a message replies to is usually deleted by now (AutoDeleteCommandAndReply).
	if m, ok := c.(tgbotapi.MessageConfig); ok && m.ReplyParameters.MessageID != 0 {
		m.ReplyParameters.AllowSendingWithoutReply = true
		c = m
	}
	sent, err := s.Bot.Send(c)
	if err == nil || !strings.Contains(err.Error(), "can't parse entities") {
		return sent, err
	}
	switch m := c.(type) {
	case tgbotapi.MessageConfig:
		if m.ParseMode != tgbotapi.ModeMarkdownV2 {
			return sent, err
		}
		m.Text, m.ParseMode = markdownEscapeRe.ReplaceAllString(m.Text, "$1"), ""
		c = m
	case tgbotapi.EditMessageTextConfig:
		if m.ParseMode != tgbotapi.ModeMarkdownV2 {
			return sent, err
		}
		m.Text, m.ParseMode = markdownEscapeRe.ReplaceAllString(m.Text, "$1"), ""
		c = m
	default:
		return sent, err
	}
	slog.Warn("Message has invalid Markdown, sending it as plain text", "error", err)
	return s.Bot.Send(c)
}

func (s *BotService) Reply(message *tgbotapi.Message, text string) {
	msg := tgbotapi.NewMessage(message.Chat.ID, text)
	msg.ParseMode = tgbotapi.ModeMarkdownV2
	msg.ReplyParameters.MessageID = message.MessageID

	if _, err := s.Send(msg); err != nil {
		slog.Error("Failed to send reply", "error", err)
	}
}

func (s *BotService) SendOrEditMessage(chatID int64, messageID int, text string, markup interface{}) {
	kb, hasKB := markup.(tgbotapi.InlineKeyboardMarkup)
	if messageID != 0 {
		editMsg := tgbotapi.NewEditMessageText(chatID, messageID, text)
		editMsg.ParseMode = tgbotapi.ModeMarkdownV2
		if hasKB {
			editMsg.ReplyMarkup = &kb
		}

		if _, err := s.Send(editMsg); err == nil {
			return
		}
	}

	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = tgbotapi.ModeMarkdownV2
	if hasKB {
		msg.ReplyMarkup = kb
	}

	if _, err := s.Send(msg); err != nil {
		slog.Error("Failed to send message", "error", err)
	}
}
