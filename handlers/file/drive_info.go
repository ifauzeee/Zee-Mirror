package file

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"
)

func handleDriveFileInfoDetailed(s *service.BotService, lang string, chatID int64, messageID int, relPath string) {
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
	switch {
	case s.Config.IndexURL != "" && file.ID != "":
		parentID := "root"
		if parent := path.Dir(targetPath); parent != "." && !strings.HasSuffix(parent, ":") {
			if entry, err := statDrive(ctx, s, parent); err == nil && entry.ID != "" {
				parentID = entry.ID
			}
		}
		link = utils.IndexFileLink(s.Config.IndexURL, parentID, file.ID, filepath.Base(relPath))
	case s.Config.IndexURL != "":
		link = utils.IndexLink(s.Config.IndexURL, s.Config.Dest(), targetPath)
	default:
		link = s.RcloneUploader.CloudLink(ctx, targetPath)
	}

	s.SendOrEditMessage(chatID, messageID, buildFileInfoMessage(lang, relPath, file), buildFileInfoKeyboard(s, lang, relPath, link))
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

func buildFileInfoMessage(lang, relPath string, file service.DriveFile) string {
	var text strings.Builder
	fmt.Fprintf(&text, i18n.Pick(lang, "%s *INFO FILE*\n", "%s *FILE INFORMATION*\n"), getFileIcon(relPath))
	text.WriteString("━━━━━━━━━━━━━━━━━━━━━━\n\n")
	fmt.Fprintf(&text, i18n.Pick(lang, "📄 *Nama:* `%s`\n", "📄 *Name:* `%s`\n"), utils.EscapeMarkdownV2Code(filepath.Base(relPath)))

	if file.Name != "" {
		fmt.Fprintf(&text, i18n.Pick(lang, "📦 *Ukuran:* `%s`\n", "📦 *Size:* `%s`\n"), utils.EscapeMarkdownV2Code(utils.FormatBytes(file.Size)))
		fmt.Fprintf(&text, i18n.Pick(lang, "🕒 *Diubah:* `%s`\n", "🕒 *Modified:* `%s`\n"), utils.EscapeMarkdownV2Code(file.ModTime))
		fmt.Fprintf(&text, i18n.Pick(lang, "🏷️ *Jenis:* `%s`\n", "🏷️ *Type:* `%s`\n"), utils.EscapeMarkdownV2Code(file.MimeType))
	} else {
		text.WriteString(i18n.Pick(lang, "_Detail file tidak tersedia, atau rclone sedang sibuk_\n", "_No details available, or rclone is busy_\n"))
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
