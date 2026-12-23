package service

import (
	"fmt"
	"html"
	"os"
	"strings"
	"time"
	"zee-mirror/internal/domain"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const (
	LineSeparator    = "━━━━━━━━━━━━━━━━━━━━━━"
	CompactSeparator = "──────────────────────"
	UnknownSize      = "Unknown"
)

func buildTaskStatusText(lang string, snapshot domain.TaskSnapshot) string {
	var text string
	switch snapshot.Status {
	case domain.StatusCompleted:
		duration := calculateDuration(snapshot)
		sizeStr := determineSizeString(snapshot)

		playlistLine := ""
		if snapshot.PlaylistCount > 0 {
			playlistLine = fmt.Sprintf("\n📋 *Playlist:* \\[%d/%d\\]", snapshot.PlaylistIndex, snapshot.PlaylistCount)
		}

		text = fmt.Sprintf("%s\n\n"+
			"📄 *Name:* `%s`\n"+
			"📦 *Size:* `%s`\n"+
			"⏱ *Time:* `%s`\n"+
			"📁 *Path:* `%s`%s",
			i18n.T(lang, "status_completed"),
			utils.EscapeMarkdownV2Code(snapshot.FileName),
			utils.EscapeMarkdownV2Code(sizeStr),
			utils.EscapeMarkdownV2Code(utils.FormatDuration(duration)),
			utils.EscapeMarkdownV2Code(snapshot.RemotePath),
			playlistLine)
	case domain.StatusFailed:
		text = fmt.Sprintf("%s\n📄 `%s`\nError: `%s`",
			i18n.T(lang, "status_failed"),
			utils.EscapeMarkdownV2Code(snapshot.FileName),
			utils.EscapeMarkdownV2Code(utils.TruncateString(snapshot.Error, 100)))
	default:
		return ""
	}
	return text
}

func calculateDuration(snapshot domain.TaskSnapshot) time.Duration {
	duration := snapshot.CompletedAt.Sub(snapshot.StartedAt)
	if snapshot.StartedAt.IsZero() {
		duration = snapshot.CompletedAt.Sub(snapshot.CreatedAt)
	}
	return duration
}

func determineSizeString(snapshot domain.TaskSnapshot) string {
	sizeStr := UnknownSize

	if snapshot.LocalPath != "" {
		if info, err := os.Stat(snapshot.LocalPath); err == nil && info.IsDir() {
			if dirSize, err := utils.CalculateDirSize(snapshot.LocalPath); err == nil && dirSize > 0 {
				sizeStr = utils.FormatBytes(dirSize)
			} else {
				if snapshot.TotalSize > 0 {
					sizeStr = utils.FormatBytes(snapshot.TotalSize)
				} else if snapshot.DownloadedSize > 0 {
					sizeStr = utils.FormatBytes(snapshot.DownloadedSize)
				}
			}
		} else {
			if snapshot.TotalSize > 0 {
				sizeStr = utils.FormatBytes(snapshot.TotalSize)
			} else if snapshot.DownloadedSize > 0 {
				sizeStr = utils.FormatBytes(snapshot.DownloadedSize)
			}
		}
	} else {
		if snapshot.TotalSize > 0 {
			sizeStr = utils.FormatBytes(snapshot.TotalSize)
		} else if snapshot.DownloadedSize > 0 {
			sizeStr = utils.FormatBytes(snapshot.DownloadedSize)
		}
	}

	return sizeStr
}

func ProfessionalMessage(title string, content string) string {
	return fmt.Sprintf("✨ *%s* ✨\n%s\n\n%s\n\n%s",
		utils.EscapeMarkdownV2(title),
		LineSeparator,
		content,
		LineSeparator)
}

func HelpDetailMessage(title, kegunaan, caraPakai, contoh, extra string) string {
	content := ""

	if kegunaan != "" {
		content += "📝 *KEGUNAAN*\n" + utils.EscapeMarkdownV2(kegunaan) + "\n\n"
	}

	if caraPakai != "" {
		content += "📌 *CARA PAKAI*\n" + utils.EscapeMarkdownV2(caraPakai) + "\n\n"
	}

	if contoh != "" {
		content += "💡 *CONTOH*\n" + utils.EscapeMarkdownV2(contoh)
	}

	if extra != "" {
		content += "\n\n" + utils.EscapeMarkdownV2(extra)
	}

	return ProfessionalMessage(title, content)
}

func GetWelcomeMessage(lang, userName string) string {
	content := i18n.T(lang, "welcome_content", utils.EscapeMarkdownV2(userName))
	return ProfessionalMessage(i18n.T(lang, "welcome_title"), content)
}

func GetStatusHeader() string {
	return fmt.Sprintf("📊 <b>STATUS TASK AKTIF</b>\n%s\n\n", LineSeparator)
}

func FormatTaskProfessional(lang string, taskSnapshot domain.TaskSnapshot) string {
	emoji := utils.StatusEmoji(string(taskSnapshot.Status))
	bar := utils.ProgressBar(taskSnapshot.Progress, 10)

	processedSize := taskSnapshot.DownloadedSize
	if taskSnapshot.Status == domain.StatusUploading {
		processedSize = taskSnapshot.UploadedSize
	}

	totalSizeStr := utils.FormatBytes(taskSnapshot.TotalSize)
	if taskSnapshot.TotalSize == 0 {
		totalSizeStr = "Unknown"
	}

	msgLine := ""
	if taskSnapshot.ProcessingMessage != "" {
		msgLine = fmt.Sprintf("💬 <b>Status:</b> <i>%s</i>\n", html.EscapeString(taskSnapshot.ProcessingMessage))
	} else if taskSnapshot.Status == domain.StatusDownloading && taskSnapshot.Progress >= 100 {
		msgLine = "💬 <b>Status:</b> <i>Memproses file...</i>\n"
	}

	playlistInfo := ""
	if taskSnapshot.PlaylistCount > 0 {
		playlistInfo = fmt.Sprintf("📋 <b>Playlist:</b> [%d/%d]\n", taskSnapshot.PlaylistIndex, taskSnapshot.PlaylistCount)
	}

	return fmt.Sprintf(
		"🏷️ <b>ID:</b> <code>%s</code> • %s <b>%s</b>\n"+
			"%s\n"+
			"%s"+
			"%s"+
			"📄 <b>File:</b> <code>%s</code>\n"+
			"📦 <b>Size:</b> <code>%s / %s</code>\n"+
			"⚡ <b>Speed:</b> <code>%s</code> • ⏱️ <b>ETA:</b> <code>%s</code>\n"+
			"🚫 <b>Cancel:</b> /cancel_%s\n",
		html.EscapeString(taskSnapshot.ID),
		emoji,
		html.EscapeString(i18n.T(lang, strings.ToLower(string(taskSnapshot.Status)))),
		bar,
		msgLine,
		playlistInfo,
		html.EscapeString(utils.TruncateString(taskSnapshot.FileName, 35)),
		html.EscapeString(utils.FormatBytes(processedSize)),
		html.EscapeString(totalSizeStr),
		html.EscapeString(utils.FormatSpeed(taskSnapshot.Speed)),
		html.EscapeString(utils.FormatDuration(taskSnapshot.ETA)),
		html.EscapeString(taskSnapshot.ID),
	)
}

func GetStartKeyboard(_ string) tgbotapi.InlineKeyboardMarkup {
	btn := tgbotapi.NewInlineKeyboardButtonData
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(btn("Status", "dashboard:status"), btn("Statistik", "dashboard:stats")),
		tgbotapi.NewInlineKeyboardRow(btn("Sistem", "dashboard:system"), btn("Storage", "dashboard:storage")),
		tgbotapi.NewInlineKeyboardRow(btn("File Drive", "dashboard:files"), btn("Media", "dashboard:media")),
		tgbotapi.NewInlineKeyboardRow(btn("Ping", "dashboard:ping"), btn("Speedtest", "dashboard:speed")),
		tgbotapi.NewInlineKeyboardRow(btn("Bantuan", "help"), btn("Tutup", "dashboard:close")),
	)
}

func GetHelpMainText(lang string) string {
	content := i18n.T(lang, "help_content")
	return ProfessionalMessage(i18n.T(lang, "help_title"), content)
}
