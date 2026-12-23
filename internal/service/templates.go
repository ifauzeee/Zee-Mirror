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

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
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
		if sizeStr == UnknownSize {
			sizeStr = i18n.Pick(lang, "Tidak diketahui", UnknownSize)
		}

		playlistLine := ""
		if snapshot.PlaylistCount > 0 {
			playlistLine = fmt.Sprintf(i18n.Pick(lang, "\n📋 *Playlist:* \\[%d/%d\\]", "\n📋 *Playlist:* \\[%d/%d\\]"), snapshot.PlaylistIndex, snapshot.PlaylistCount)
		}

		text = fmt.Sprintf("%s\n\n"+
			i18n.Pick(lang, "📄 *Nama:* `%s`\n", "📄 *Name:* `%s`\n")+
			i18n.Pick(lang, "📦 *Ukuran:* `%s`\n", "📦 *Size:* `%s`\n")+
			i18n.Pick(lang, "⏱ *Waktu:* `%s`\n", "⏱ *Time:* `%s`\n")+
			i18n.Pick(lang, "📁 *Lokasi:* `%s`%s", "📁 *Path:* `%s`%s"),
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
			utils.EscapeMarkdownV2Code(utils.TruncateString(i18n.Error(lang, snapshot.Error), 100)))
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

func HelpDetailMessage(lang, title, kegunaan, caraPakai, contoh, extra string) string {
	content := ""

	if kegunaan != "" {
		content += i18n.Pick(lang, "📝 *KEGUNAAN*\n", "📝 *WHAT IT DOES*\n") + utils.EscapeMarkdownV2(kegunaan) + "\n\n"
	}

	if caraPakai != "" {
		content += i18n.Pick(lang, "📌 *CARA PAKAI*\n", "📌 *HOW TO USE*\n") + utils.EscapeMarkdownV2(caraPakai) + "\n\n"
	}

	if contoh != "" {
		content += i18n.Pick(lang, "💡 *CONTOH*\n", "💡 *EXAMPLES*\n") + utils.EscapeMarkdownV2(contoh)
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

func GetStatusHeader(lang string) string {
	return fmt.Sprintf(i18n.Pick(lang, "📊 <b>STATUS TASK AKTIF</b>\n%s\n\n", "📊 <b>ACTIVE TASKS</b>\n%s\n\n"), LineSeparator)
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
		totalSizeStr = i18n.Pick(lang, "Tidak diketahui", "Unknown")
	}

	msgLine := ""
	if taskSnapshot.ProcessingMessage != "" {
		msgLine = fmt.Sprintf("💬 <b>Status:</b> <i>%s</i>\n", html.EscapeString(i18n.Error(lang, taskSnapshot.ProcessingMessage)))
	} else if taskSnapshot.Status == domain.StatusDownloading && taskSnapshot.Progress >= 100 {
		msgLine = i18n.Pick(lang, "💬 <b>Status:</b> <i>Memproses file...</i>\n", "💬 <b>Status:</b> <i>Processing the file...</i>\n")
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
			i18n.Pick(lang, "📦 <b>Ukuran:</b> <code>%s / %s</code>\n", "📦 <b>Size:</b> <code>%s / %s</code>\n")+
			i18n.Pick(lang, "⚡ <b>Kecepatan:</b> <code>%s</code> • ⏱️ <b>Sisa:</b> <code>%s</code>\n", "⚡ <b>Speed:</b> <code>%s</code> • ⏱️ <b>Left:</b> <code>%s</code>\n")+
			i18n.Pick(lang, "🚫 <b>Batalkan:</b> /cancel_%s\n", "🚫 <b>Cancel:</b> /cancel_%s\n"),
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

func GetStartKeyboard(lang string) tgbotapi.InlineKeyboardMarkup {
	btn := tgbotapi.NewInlineKeyboardButtonData
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(btn("Status", "dashboard:status"), btn(i18n.Pick(lang, "Statistik", "Statistics"), "dashboard:stats")),
		tgbotapi.NewInlineKeyboardRow(btn(i18n.Pick(lang, "Sistem", "System"), "dashboard:system"), btn("Storage", "dashboard:storage")),
		tgbotapi.NewInlineKeyboardRow(btn(i18n.Pick(lang, "File Drive", "Drive Files"), "dashboard:files"), btn("Media", "dashboard:media")),
		tgbotapi.NewInlineKeyboardRow(btn("Ping", "dashboard:ping"), btn("Speedtest", "dashboard:speed")),
		tgbotapi.NewInlineKeyboardRow(btn(i18n.Pick(lang, "Bantuan", "Help"), "help"), btn(i18n.Pick(lang, "Tutup", "Close"), "dashboard:close")),
	)
}

func GetHelpMainText(lang string) string {
	content := i18n.T(lang, "help_content")
	return ProfessionalMessage(i18n.T(lang, "help_title"), content)
}
