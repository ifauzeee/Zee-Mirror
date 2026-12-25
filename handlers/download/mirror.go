package download

import (
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

func invalidDestMessage(lang string) string {
	return service.GetErrorMessage(i18n.Pick(lang, "FORMAT SALAH", "INVALID FORMAT"),
		i18n.Pick(lang, "Tujuan harus berbentuk `remote:/folder`", "The destination must look like `remote:/folder`"))
}

// destRe matches a remote from rclone.conf. Other forms would reach this server's files: without ":"
// rclone uses a local folder, and ":local:/x" or "a,opt=b:" define a remote on the spot.
var destRe = regexp.MustCompile(`^\w[\w.+@-]*:`)

// destsFrom reads the "remote:/a" or "remote:/a|remote:/b" destinations of a command.
func destsFrom(args string) ([]string, bool) {
	arg := utils.ExtractDest(args)
	if arg == "" {
		return nil, true
	}
	dests := strings.SplitN(arg, "|", 2)
	for _, dest := range dests {
		if !destRe.MatchString(dest) {
			return nil, false
		}
	}
	return dests, true
}

// textURL finds the link of a command, first in its arguments and then in the message it replies to.
func textURL(message *tgbotapi.Message, args string) string {
	texts := []string{args}
	if reply := message.ReplyToMessage; reply != nil {
		texts = append(texts, reply.Text, reply.Caption)
	}
	for _, text := range texts {
		if url := utils.ExtractMagnetFromText(text); url != "" {
			return url
		}
		if url := utils.ExtractURLFromText(text); url != "" {
			return url
		}
	}
	return ""
}

func replyTo(message *tgbotapi.Message) int {
	if message.ReplyToMessage == nil {
		return 0
	}
	return message.ReplyToMessage.MessageID
}

func replyTranslated(s *service.BotService, message *tgbotapi.Message, key string) {
	msg := tgbotapi.NewMessage(message.Chat.ID, i18n.T(s.GetUserLanguage(message.From.ID), key))
	msg.ParseMode = tgbotapi.ModeMarkdownV2
	if sent, err := s.Send(msg); err == nil {
		s.AutoDeleteMessage(message.Chat.ID, sent.MessageID, 30*time.Second)
	}
}

func HandleMirror(s *service.BotService, message *tgbotapi.Message, args string) {
	handleTransfer(s, message, args, service.TypeMirror)
}

func HandleLeech(s *service.BotService, message *tgbotapi.Message, args string) {
	handleTransfer(s, message, args, service.TypeLeech)
}

func handleTransfer(s *service.BotService, message *tgbotapi.Message, args string, taskType service.TaskType) {
	lang := s.GetUserLanguage(message.From.ID)
	url, zip, unzip, password, quality, name, _, _ := utils.ParseFlags(args)
	dests, ok := destsFrom(args)
	if !ok {
		s.Reply(message, invalidDestMessage(lang))
		return
	}

	if message.ReplyToMessage != nil {
		fileID, replyName, fileSize := s.ExtractFileFromReply(message.ReplyToMessage)
		if fileID != "" {
			// A .torrent file keeps its name: the bot recognizes it by the extension.
			if name != "" && !strings.HasSuffix(strings.ToLower(replyName), ".torrent") {
				replyName = name
			}
			go s.HandleTelegramFileDownload(message, fileID, replyName, fileSize, taskType, zip, unzip, password, quality, dests...)
			return
		}
	}

	if url == "" {
		url = textURL(message, args)
	}
	if url == "" {
		replyTranslated(s, message, "reply_required")
		return
	}

	if strings.Contains(url, "youtube.com") || strings.Contains(url, "youtu.be") {
		if taskType == service.TypeLeech {
			HandleYTDLPLeech(s, message, args)
		} else {
			HandleYTDLP(s, message, args)
		}
		return
	}

	fileName := name
	if fileName == "" {
		fileName = utils.GetFileNameFromURL(url)
		if utils.IsGenericName(fileName) {
			if resolved := utils.ResolveFileName(url); resolved != "" {
				fileName = resolved
			}
		}
	}

	task, err := s.TaskManager.CreateTask(service.NewTask{
		Type: taskType, URL: url, FileName: fileName, Dests: dests,
		Zip: zip, Unzip: unzip, Password: password, Quality: quality,
		ChatID: message.Chat.ID, MessageID: message.MessageID, ReplyID: replyTo(message), UserID: message.From.ID,
	})
	if err != nil {
		s.HandleCreateTaskError(message.Chat.ID, message.MessageID, message.From.ID, err)
		return
	}
	slog.Info("Task created", "taskID", task.ID, "type", taskType, "url", url)

	confirmMsg := tgbotapi.NewMessage(message.Chat.ID,
		service.GetSuccessMessage(i18n.Pick(lang, "TASK MASUK ANTREAN", "TASK QUEUED"),
			fmt.Sprintf("Task: `%s`\nFile: `%s`", task.ID, utils.EscapeMarkdownV2Code(fileName))))
	confirmMsg.ParseMode = tgbotapi.ModeMarkdownV2
	if sent, err := s.Send(confirmMsg); err != nil {
		slog.Error("Failed to send confirmation", "error", err, "taskID", task.ID)
	} else {
		task.Update(func() { task.QueueMessageID = sent.MessageID })
	}

	s.UpdateSharedDashboard(message.Chat.ID, true)
	s.HandleAutoDelete(task)
}
