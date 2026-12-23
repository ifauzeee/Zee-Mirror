package file

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os/exec"
	"slices"
	"strings"
	"time"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

const (
	IconFolder = "📂"
	IconFile   = "📄"
	CmdClose   = "close"
)

func HandleDriveList(s *service.BotService, message *tgbotapi.Message, args string) {
	ShowDriveList(s, message, args, 0, 0)
}

// ShowDriveList shows one page of a folder in a new message, or in an existing one if editMessageID is set.
func ShowDriveList(s *service.BotService, message *tgbotapi.Message, args string, editMessageID, page int) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAuthorized(message.From.ID) {
		return
	}

	slog.Info("Drive list request", "userID", message.From.ID, "args", args, "editMsgID", editMessageID)

	fullPath, relPath := resolveDrivePath(s, args)
	slog.Debug("Listing drive path", "fullPath", fullPath)
	base := strings.TrimSuffix(s.Config.Dest(), "/")
	if hasParentRef(args) || (!insideFolder(fullPath, base) && !s.IsAdmin(message.From.ID)) {
		denyAccess(s, message)
		return
	}

	sent, err := sendLoadingStatus(s, lang, message.Chat.ID, editMessageID)
	if err != nil {
		slog.Error("Error preparing status message", "error", err)
		return
	}

	files, err := listDriveFiles(s, fullPath)
	if err != nil {
		handleDriveError(s, message.Chat.ID, sent.MessageID, i18n.Pick(lang, "Gagal memuat daftar file", "Could not load the files"), err)
		return
	}

	slog.Debug("Drive list found items", "count", len(files))

	if tryJumpToFileInfo(s, lang, message, sent.MessageID, relPath, files) {
		return
	}

	slices.SortStableFunc(files, func(a, b service.DriveFile) int {
		switch {
		case a.IsDir == b.IsDir:
			return 0
		case a.IsDir:
			return -1
		}
		return 1
	})
	renderDriveList(s, lang, message.Chat.ID, sent.MessageID, relPath, files, page)
}

func insideFolder(path, base string) bool {
	return path == base || strings.HasPrefix(path, base+"/")
}

func resolveDrivePath(s *service.BotService, args string) (string, string) {
	basePath := strings.TrimSuffix(s.Config.Dest(), "/")
	fullPath := basePath

	if args != "" {
		if strings.HasPrefix(args, "/") {
			remoteName := strings.Split(s.Config.Dest(), ":")[0]
			fullPath = remoteName + ":" + args
		} else {
			fullPath = basePath + "/" + strings.TrimPrefix(args, "/")
		}
	}
	fullPath = strings.TrimSuffix(fullPath, "/")

	baseRel := ""
	if strings.Contains(s.Config.Dest(), ":") {
		parts := strings.SplitN(s.Config.Dest(), ":", 2)
		if len(parts) > 1 {
			baseRel = strings.Trim(parts[1], "/")
		}
	}

	relPath := ""
	if strings.Contains(fullPath, ":") {
		parts := strings.SplitN(fullPath, ":", 2)
		if len(parts) > 1 {
			fullPathAfterRemote := strings.Trim(parts[1], "/")
			if baseRel != "" && (fullPathAfterRemote == baseRel || strings.HasPrefix(fullPathAfterRemote, baseRel+"/")) {
				relPath = strings.TrimPrefix(fullPathAfterRemote, baseRel)
				relPath = strings.TrimPrefix(relPath, "/")
			} else {
				relPath = "/" + fullPathAfterRemote
			}
		}
	}
	return fullPath, relPath
}

func sendLoadingStatus(s *service.BotService, lang string, chatID int64, editMessageID int) (*tgbotapi.Message, error) {
	loadingText := i18n.Pick(lang, "🔍 *Memuat daftar file\\.\\.\\.*", "🔍 *Loading the files\\.\\.\\.*")
	if editMessageID != 0 {
		editMsg := tgbotapi.NewEditMessageText(chatID, editMessageID, loadingText)
		editMsg.ParseMode = tgbotapi.ModeMarkdownV2
		m, err := s.Send(editMsg)
		if err == nil {
			return &m, nil
		}
	}

	statusMsg := tgbotapi.NewMessage(chatID, loadingText)
	statusMsg.ParseMode = tgbotapi.ModeMarkdownV2
	m, err := s.Send(statusMsg)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func handleDriveError(s *service.BotService, chatID int64, messageID int, title string, err error) {
	slog.Error("Drive operation error", "title", title, "error", err)
	errorText := fmt.Sprintf("❌ *%s*\n\nError: %s", title, utils.EscapeMarkdownV2(err.Error()))
	editMsg := tgbotapi.NewEditMessageText(chatID, messageID, errorText)
	editMsg.ParseMode = tgbotapi.ModeMarkdownV2
	_, _ = s.Send(editMsg)
}

func tryJumpToFileInfo(s *service.BotService, lang string, message *tgbotapi.Message, messageID int, relPath string, files []service.DriveFile) bool {
	if len(files) == 1 && !files[0].IsDir {
		fileName := files[0].Name
		if relPath == fileName || strings.HasSuffix(relPath, "/"+fileName) {
			slog.Info("Target is a file, jumping to info view", "relPath", relPath, "messageID", messageID)
			handleDriveFileInfoDetailed(s, lang, message.Chat.ID, messageID, relPath)
			return true
		}
	}
	return false
}

func renderDriveList(s *service.BotService, lang string, chatID int64, messageID int, relPath string, files []service.DriveFile, page int) {
	currentPathForUI := relPath
	if !strings.HasPrefix(currentPathForUI, "/") {
		currentPathForUI = "/" + currentPathForUI
	}

	text := formatDriveFileList(lang, currentPathForUI, files, page)
	keyboard := buildDriveNavigationKeyboard(s, lang, files, relPath, page)

	editMsg := tgbotapi.NewEditMessageText(chatID, messageID, text)
	editMsg.ParseMode = tgbotapi.ModeMarkdownV2
	editMsg.ReplyMarkup = &keyboard

	if _, err := s.Send(editMsg); err != nil {
		slog.Error("Error sending final list message", "error", err)
		handleDriveError(s, chatID, messageID, i18n.Pick(lang, "Gagal menampilkan daftar file", "Could not show the files"), err)
	}
}

func listDriveFiles(s *service.BotService, path string) ([]service.DriveFile, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	configPath := s.TaskManager.ConfigDir + "/rclone.conf"
	args := []string{
		"lsjson",
		path,
		"--config", configPath,
		"--no-modtime",
	}

	cmd := exec.CommandContext(ctx, "rclone", args...)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("rclone lsjson failed: %w", err)
	}

	var files []service.DriveFile
	if err := json.Unmarshal(output, &files); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return files, nil
}

// formatDriveFileList needs the folders first in files.
func formatDriveFileList(lang, path string, files []service.DriveFile, page int) string {
	var text strings.Builder

	text.WriteString(i18n.Pick(lang, "📂 *FILE DRIVE*\n", "📂 *DRIVE FILES*\n"))
	text.WriteString("━━━━━━━━━━━━━━━━━━━━━━\n\n")
	fmt.Fprintf(&text, "📍 *PATH:* `%s`\n\n", utils.EscapeMarkdownV2Code(path))

	if len(files) == 0 {
		text.WriteString(i18n.Pick(lang, "📭 _Folder ini kosong_\n", "📭 _This folder is empty_\n"))
	} else {
		section := ""
		for _, f := range drivePage(files, page) {
			title, line := i18n.Pick(lang, "📄 *FILE*\n", "📄 *FILES*\n"), ""
			if f.IsDir {
				title = i18n.Pick(lang, "📁 *FOLDER*\n", "📁 *FOLDERS*\n")
				line = fmt.Sprintf("%s `%s`\n", IconFolder, utils.EscapeMarkdownV2Code(utils.TruncateString(f.Name, 40)))
			} else {
				line = fmt.Sprintf("%s `%s` \\(%s\\)\n", getFileIcon(f.Name),
					utils.EscapeMarkdownV2Code(utils.TruncateString(f.Name, 35)),
					utils.EscapeMarkdownV2(utils.FormatBytes(f.Size)))
			}
			if title != section {
				text.WriteString(title)
				section = title
			}
			text.WriteString(line)
		}

		folderCount := 0
		for _, f := range files {
			if f.IsDir {
				folderCount++
			}
		}
		text.WriteString(i18n.Pick(lang, "\n📊 *RINGKASAN*\n", "\n📊 *SUMMARY*\n"))
		fmt.Fprintf(&text, i18n.Pick(lang, "📂 Folder: `%d`\n", "📂 Folders: `%d`\n"), folderCount)
		fmt.Fprintf(&text, i18n.Pick(lang, "📄 File: `%d`\n", "📄 Files: `%d`\n"), len(files)-folderCount)
		if pages := pageCount(len(files)); pages > 1 {
			fmt.Fprintf(&text, i18n.Pick(lang, "Halaman `%d/%d`\n", "Page `%d/%d`\n"), max(0, min(page, pages-1))+1, pages)
		}
	}

	text.WriteString("\n━━━━━━━━━━━━━━━━━━━━━━")
	return text.String()
}
