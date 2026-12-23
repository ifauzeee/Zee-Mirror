package download

import (
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

var invalidDestMessage = service.GetErrorMessage("INVALID FORMAT", "Tujuan harus berbentuk `remote:/folder`")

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

func HandleMirror(s *service.BotService, message *tgbotapi.Message, args string) {
	url, zip, unzip, password, quality, name, _, _ := utils.ParseFlags(args)
	dests, ok := destsFrom(args)
	if !ok {
		s.Reply(message, invalidDestMessage)
		return
	}
	var fileName string

	if name != "" {
		fileName = name
	}

	if message.ReplyToMessage != nil {
		fileID, replyName, fileSize := s.ExtractFileFromReply(message.ReplyToMessage)
		if fileID != "" {
			go s.HandleTelegramFileDownload(message, fileID, replyName, fileSize, service.TypeMirror, zip, unzip, password, quality, dests...)
			return
		}
	}

	if url != "" {
		if fileName == "" {
			fileName = utils.GetFileNameFromURL(url)
			if utils.IsGenericName(fileName) {
				resolvedName := utils.ResolveFileName(url)
				if resolvedName != "" {
					fileName = resolvedName
					slog.Debug("Resolved filename from header", "filename", fileName)
				}
			}
		}

		if strings.Contains(url, "youtube.com") || strings.Contains(url, "youtu.be") {
			HandleYTDLP(s, message, args)
			return
		}
		replyID := 0
		if message.ReplyToMessage != nil {
			replyID = message.ReplyToMessage.MessageID
		}
		task, err := s.TaskManager.CreateTask(service.TypeMirror, url, fileName, message.Chat.ID, message.MessageID, replyID, message.From.ID, zip, unzip, password, quality, 0, "", false, dests...)
		if err != nil {
			s.HandleCreateTaskError(message.Chat.ID, message.MessageID, err)
			return
		}
		slog.Info("Mirror task created", "taskID", task.ID, "url", url)

		confirmMsg := tgbotapi.NewMessage(message.Chat.ID,
			service.GetSuccessMessage("TASK QUEUED",
				fmt.Sprintf("Task: `%s`\nFile: `%s`",
					task.ID, utils.EscapeMarkdownV2(fileName))))
		confirmMsg.ParseMode = tgbotapi.ModeMarkdownV2
		if _, err := s.Send(confirmMsg); err != nil {
			slog.Error("Failed to send mirror confirmation", "error", err, "taskID", task.ID)
		}

		s.UpdateSharedDashboard(message.Chat.ID, true)
		s.HandleAutoDelete(task)
		return
	}

	lang := s.GetUserLanguage(message.From.ID)
	msg := tgbotapi.NewMessage(message.Chat.ID, i18n.T(lang, "reply_required"))
	msg.ParseMode = tgbotapi.ModeMarkdownV2
	_, _ = s.Send(msg)
}

func HandleLeech(s *service.BotService, message *tgbotapi.Message, args string) {
	url, zip, unzip, password, quality, name, _, _ := utils.ParseFlags(args)
	dests, ok := destsFrom(args)
	if !ok {
		s.Reply(message, invalidDestMessage)
		return
	}
	if url == "" {
		url = utils.ExtractMagnetFromText(args)
	}
	if url == "" {
		url = utils.ExtractURLFromText(args)
	}

	if url == "" && message.ReplyToMessage == nil {
		lang := s.GetUserLanguage(message.From.ID)
		msg := tgbotapi.NewMessage(message.Chat.ID, i18n.T(lang, "invalid_url"))
		msg.ParseMode = tgbotapi.ModeMarkdownV2
		_, _ = s.Send(msg)
		return
	}

	if message.ReplyToMessage != nil {
		fileID, replyName, fileSize := s.ExtractFileFromReply(message.ReplyToMessage)
		if fileID != "" {
			go s.HandleTelegramFileDownload(message, fileID, replyName, fileSize, service.TypeLeech, zip, unzip, password, quality, dests...)
			return
		}
	}

	if url != "" {
		if strings.Contains(url, "youtube.com") || strings.Contains(url, "youtu.be") {
			HandleYTDLPLeech(s, message, args)
			return
		}

		fileName := name
		if fileName == "" {
			fileName = utils.GetFileNameFromURL(url)
		}
		replyID := 0
		if message.ReplyToMessage != nil {
			replyID = message.ReplyToMessage.MessageID
		}
		task, err := s.TaskManager.CreateTask(service.TypeLeech, url, fileName, message.Chat.ID, message.MessageID, replyID, message.From.ID, zip, unzip, password, quality, 0, "", false, dests...)
		if err != nil {
			s.HandleCreateTaskError(message.Chat.ID, message.MessageID, err)
			return
		}
		slog.Info("Leech task created", "taskID", task.ID, "url", url)

		confirmMsg := tgbotapi.NewMessage(message.Chat.ID,
			service.GetSuccessMessage("TASK QUEUED",
				fmt.Sprintf("Task: `%s`\nFile: `%s`",
					task.ID, utils.EscapeMarkdownV2(fileName))))
		confirmMsg.ParseMode = tgbotapi.ModeMarkdownV2
		if _, err := s.Send(confirmMsg); err != nil {
			slog.Error("Failed to send leech confirmation", "error", err, "taskID", task.ID)
		}

		s.UpdateSharedDashboard(message.Chat.ID, true)
		s.HandleAutoDelete(task)
	}
}

func GetErrorMessage(title, content string) string {
	return fmt.Sprintf("❌ *%s*\n\n%s", title, content)
}
