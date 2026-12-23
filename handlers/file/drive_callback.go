package file

import (
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

func HandleDriveCallback(s *service.BotService, callback *tgbotapi.CallbackQuery, parts []string) {
	lang := s.GetUserLanguage(callback.From.ID)
	answer := ""
	defer func() { _, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, answer)) }()
	if len(parts) < 2 {
		return
	}

	message := &tgbotapi.Message{Chat: callback.Message.Chat, From: callback.From}
	page := 0
	switch parts[1] {
	case "home", "h":
		ShowDriveList(s, message, "", callback.Message.MessageID, 0)
		return
	case CmdClose, "x", "cancel_delete", "xf":
		_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(callback.Message.Chat.ID, callback.Message.MessageID))
		return
	case "p":
		if len(parts) > 3 {
			page, _ = strconv.Atoi(parts[2])
			parts = append([]string{"dr", "c"}, parts[3:]...)
		}
	}

	fullPath, ok := resolveCallbackPath(s, parts)
	if !ok {
		answer = i18n.Pick(lang, "❌ Tombol kedaluwarsa, buka lagi dengan /ls", "❌ This button has expired, open /ls again")
		return
	}
	switch parts[1] {
	case "cd", "c":
		ShowDriveList(s, message, fullPath, callback.Message.MessageID, page)
	case "info", "i":
		handleDriveFileInfoDetailed(s, lang, callback.Message.Chat.ID, callback.Message.MessageID, fullPath)
	case "confirm_delete", "df":
		answer = executeDelete(s, callback, fullPath)
	}
}

func resolveCallbackPath(s *service.BotService, parts []string) (string, bool) {
	if len(parts) < 3 {
		return "", false
	}
	fullPath := strings.Join(parts[2:], ":")
	if id, isID := strings.CutPrefix(fullPath, "id:"); isID {
		return s.GetPath(id)
	}
	return fullPath, true
}

// deletePath returns the full path for /rm, or false for the folder of the bot itself or anything outside it.
func deletePath(s *service.BotService, name string) (string, bool) {
	name = path.Clean("/" + strings.ReplaceAll(name, `\`, "/"))
	return strings.TrimSuffix(s.Config.Dest(), "/") + name, name != "/"
}

func executeDelete(s *service.BotService, callback *tgbotapi.CallbackQuery, fileName string) string {
	lang := s.GetUserLanguage(callback.From.ID)
	if !s.IsAdmin(callback.From.ID) {
		return i18n.Pick(lang, "❌ Hanya Admin", "❌ Admin only")
	}
	targetPath, ok := deletePath(s, fileName)
	if !ok || hasParentRef(fileName) {
		return i18n.Pick(lang, "❌ Path tidak valid", "❌ Invalid path")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var output []byte
	file, err := statDrive(ctx, s, targetPath)
	if err == nil {
		command := "deletefile"
		if file.IsDir {
			command = "purge"
		}
		slog.Info("Deleting from drive", "path", targetPath, "command", command, "userID", callback.From.ID)
		output, err = exec.CommandContext(ctx, "rclone", command, targetPath, "--config", s.TaskManager.ConfigDir+"/rclone.conf").CombinedOutput()
	}
	if err != nil {
		slog.Error("Failed to delete from drive", "error", err, "path", targetPath, "output", string(output))
		s.EditMessage(callback.Message.Chat.ID, callback.Message.MessageID, fmt.Sprintf(i18n.Pick(lang, "❌ *Gagal menghapus file/folder*\n\nTujuan: `%s`\nError: `%s`\nOutput: `%s`", "❌ *Could not delete the file/folder*\n\nTarget: `%s`\nError: `%s`\nOutput: `%s`"),
			utils.EscapeMarkdownV2Code(fileName),
			utils.EscapeMarkdownV2Code(err.Error()),
			utils.EscapeMarkdownV2Code(utils.TruncateString(string(output), 100))))
		return i18n.Pick(lang, "❌ Gagal menghapus", "❌ Could not delete it")
	}

	s.EditMessage(callback.Message.Chat.ID, callback.Message.MessageID,
		fmt.Sprintf(i18n.Pick(lang, "✅ *Berhasil dihapus*\n\n📁 `%s`", "✅ *Deleted*\n\n📁 `%s`"), utils.EscapeMarkdownV2Code(fileName)))
	return i18n.Pick(lang, "✅ Dihapus", "✅ Deleted")
}
