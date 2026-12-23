package file

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/utils"
)

func handleDriveFileInfoDetailed(s *service.BotService, chatID int64, messageID int, relPath string) {
	targetPath, _ := resolveDrivePath(s, relPath)

	slog.Debug("Detailed drive info request", "relPath", relPath, "targetPath", targetPath)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	file, err := statDrive(ctx, s, targetPath)
	if err != nil {
		slog.Error("rclone lsjson failed for info", "error", err, "path", targetPath)
	}
	// Only /share makes a file public.
	link := ""
	if s.Config.IndexURL != "" {
		link = generateIndexLink(s, targetPath)
	} else {
		link = s.RcloneUploader.CloudLink(ctx, targetPath)
	}

	s.SendOrEditMessage(chatID, messageID, buildFileInfoMessage(relPath, file), buildFileInfoKeyboard(s, relPath, link))
}

func statDrive(ctx context.Context, s *service.BotService, targetPath string) (file service.DriveFile, err error) {
	output, err := exec.CommandContext(ctx, "rclone", "lsjson", "--stat", targetPath, "--config", s.TaskManager.ConfigDir+"/rclone.conf").Output()
	if err != nil {
		return file, err
	}
	if err = json.Unmarshal(output, &file); err == nil && file.Name == "" {
		err = fmt.Errorf("%w: %s", domain.ErrNotFound, targetPath)
	}
	return file, err
}

func generateIndexLink(s *service.BotService, targetPath string) string {
	targetPathSlash := strings.ReplaceAll(targetPath, "\\", "/")
	rcloneDestSlash := strings.ReplaceAll(s.Config.Dest(), "\\", "/")
	rcloneDestSlash = strings.TrimRight(rcloneDestSlash, "/")

	var relPath string
	if strings.HasPrefix(targetPathSlash, rcloneDestSlash) {
		relPath = strings.TrimPrefix(targetPathSlash, rcloneDestSlash)
	} else {
		parts := strings.SplitN(targetPathSlash, ":", 2)
		if len(parts) > 1 {
			relPath = parts[1]
		} else {
			relPath = targetPathSlash
		}
	}

	relPath = strings.TrimLeft(relPath, "/")
	pathParts := strings.Split(relPath, "/")
	for i, part := range pathParts {
		pathParts[i] = url.PathEscape(part)
	}
	encodedPath := strings.Join(pathParts, "/")
	baseURL := strings.TrimRight(s.Config.IndexURL, "/")
	return fmt.Sprintf("%s/%s", baseURL, encodedPath)
}

func buildFileInfoMessage(relPath string, file service.DriveFile) string {
	var text strings.Builder
	fmt.Fprintf(&text, "%s *FILE INFORMATION*\n", getFileIcon(relPath))
	text.WriteString("━━━━━━━━━━━━━━━━━━━━━━\n\n")
	fmt.Fprintf(&text, "📄 *Name:* `%s`\n", utils.EscapeMarkdownV2Code(filepath.Base(relPath)))

	if file.Name != "" {
		fmt.Fprintf(&text, "📦 *Size:* `%s`\n", utils.EscapeMarkdownV2Code(utils.FormatBytes(file.Size)))
		fmt.Fprintf(&text, "🕒 *Modified:* `%s`\n", utils.EscapeMarkdownV2Code(file.ModTime))
		fmt.Fprintf(&text, "🏷️ *MimeType:* `%s`\n", utils.EscapeMarkdownV2Code(file.MimeType))
	} else {
		text.WriteString("_Metadata limited atau rclone sedang sibuk_\n")
	}

	text.WriteString("\n━━━━━━━━━━━━━━━━━━━━━━")
	return text.String()
}

func getFileIcon(filename string) string {
	lower := strings.ToLower(filename)

	switch {
	case strings.HasSuffix(lower, ".mp4"), strings.HasSuffix(lower, ".mkv"),
		strings.HasSuffix(lower, ".avi"), strings.HasSuffix(lower, ".mov"):
		return "🎬"
	case strings.HasSuffix(lower, ".mp3"), strings.HasSuffix(lower, ".flac"),
		strings.HasSuffix(lower, ".wav"), strings.HasSuffix(lower, ".aac"):
		return "🎵"
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"),
		strings.HasSuffix(lower, ".png"), strings.HasSuffix(lower, ".gif"):
		return "🖼️"
	case strings.HasSuffix(lower, ".pdf"):
		return "📕"
	case strings.HasSuffix(lower, ".doc"), strings.HasSuffix(lower, ".docx"):
		return IconFile
	case strings.HasSuffix(lower, ".xls"), strings.HasSuffix(lower, ".xlsx"):
		return "📊"
	case strings.HasSuffix(lower, ".zip"), strings.HasSuffix(lower, ".rar"),
		strings.HasSuffix(lower, ".7z"), strings.HasSuffix(lower, ".tar"):
		return "🗜️"
	case strings.HasSuffix(lower, ".exe"), strings.HasSuffix(lower, ".msi"):
		return "⚙️"
	case strings.HasSuffix(lower, ".iso"):
		return "💿"
	default:
		return IconFile
	}
}
