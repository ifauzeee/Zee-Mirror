package service

import (
	"fmt"
	"html"
	"net/url"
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
	RepoURL          = "https://github.com/ifauzeee/Zee-Mirror"
	UnknownSize      = "Unknown"
)

func buildTaskStatusText(lang string, snapshot domain.TaskSnapshot, baseURL string) string {
	var text string
	switch snapshot.Status {
	case domain.StatusCompleted:
		duration := calculateDuration(snapshot)
		sizeStr := determineSizeString(snapshot)

		playlistLine := ""
		if snapshot.PlaylistCount > 0 {
			playlistLine = fmt.Sprintf("\n📋 *Playlist:* \\[%d/%d\\]", snapshot.PlaylistIndex, snapshot.PlaylistCount)
		}

		md5Line := ""
		if snapshot.MD5 != "" {
			md5Line = fmt.Sprintf("\n🔐 *MD5:* `%s`", utils.EscapeMarkdownV2Code(snapshot.MD5))
		}

		streamLine := ""
		if baseURL != "" && snapshot.FileName != "" {
			streamURL := strings.TrimRight(baseURL, "/") + "/stream/" + url.PathEscape(snapshot.FileName)
			streamLine = fmt.Sprintf("\n🌊 *Stream:* `%s`", utils.EscapeMarkdownV2Code(streamURL))
		}

		text = fmt.Sprintf("%s\n\n"+
			"📄 *Name:* `%s`\n"+
			"📦 *Size:* `%s`\n"+
			"⏱ *Time:* `%s`\n"+
			"📁 *Path:* `%s`%s%s%s",
			i18n.T(lang, "status_completed"),
			utils.EscapeMarkdownV2Code(snapshot.FileName),
			utils.EscapeMarkdownV2Code(sizeStr),
			utils.EscapeMarkdownV2Code(utils.FormatDuration(duration)),
			utils.EscapeMarkdownV2Code(snapshot.RemotePath),
			playlistLine,
			md5Line,
			streamLine)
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

// EmptyKeyboard is a keyboard with no buttons. A zero InlineKeyboardMarkup
// serialises "inline_keyboard" as null, which Telegram rejects.
func EmptyKeyboard() tgbotapi.InlineKeyboardMarkup {
	return tgbotapi.InlineKeyboardMarkup{InlineKeyboard: [][]tgbotapi.InlineKeyboardButton{}}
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

func GetHelpKeyboard(_ string) tgbotapi.InlineKeyboardMarkup {
	return HelpKeyboard("main")
}

var helpCategories = []struct {
	key, label string
	cmds       []string
}{
	{"download", "Download", []string{"mirror", "leech", "ytdlp", "ytdlpleech", "viking", "torrent", "clone", "batch", "search"}},
	{"monitor", "Monitor", []string{"status", "stats", "system", "health", "logs", "ping", "speed"}},
	{"files", "Files", []string{"ls", "mkdir", "rm", "mv", "share", "find"}},
	{"media", "Media", []string{"extractaudio", "compress", "thumbnail", "screenshots", "subtitle", "hardsub", "rescale", "convert", "mediainfo"}},
	{"task", "Task", []string{"cancel", "cancelall"}},
	{"storage", "Storage", []string{"storages", "setstorage"}},
	{"admin", "Admin", []string{"authorize", "unauthorize", "users", "setalertchannel", "setlogchannel"}},
	{"recovery", "Recovery", []string{"recover", "recoverystatus"}},
}

func helpRows(btns []tgbotapi.InlineKeyboardButton, perRow int) [][]tgbotapi.InlineKeyboardButton {
	var rows [][]tgbotapi.InlineKeyboardButton
	for i := 0; i < len(btns); i += perRow {
		rows = append(rows, btns[i:min(i+perRow, len(btns))])
	}
	return rows
}

// HelpKeyboard builds the buttons for a help page: the main menu lists the
// categories, a category lists its commands, and every other page goes back.
func HelpKeyboard(action string) tgbotapi.InlineKeyboardMarkup {
	back := tgbotapi.NewInlineKeyboardButtonData("Kembali", "help:main")
	var rows [][]tgbotapi.InlineKeyboardButton

	switch action {
	case "main":
		var cats []tgbotapi.InlineKeyboardButton
		for _, c := range helpCategories {
			cats = append(cats, tgbotapi.NewInlineKeyboardButtonData(c.label, "help:"+c.key))
		}
		cats = append(cats,
			tgbotapi.NewInlineKeyboardButtonData("Pengaturan", "help:settings"),
			tgbotapi.NewInlineKeyboardButtonData("Semua command", "help:all"))
		rows = helpRows(cats, 2)
		rows = append(rows, []tgbotapi.InlineKeyboardButton{tgbotapi.NewInlineKeyboardButtonData("Tutup", "help:close")})
	default:
		parent := ""
		for _, c := range helpCategories {
			if c.key == action {
				var cmds []tgbotapi.InlineKeyboardButton
				for _, cmd := range c.cmds {
					cmds = append(cmds, tgbotapi.NewInlineKeyboardButtonData("/"+cmd, "help:cmd_"+cmd))
				}
				rows = helpRows(cmds, 3)
				break
			}
			for _, cmd := range c.cmds {
				if "cmd_"+cmd == action {
					parent = c.key
				}
			}
		}
		if parent != "" {
			back = tgbotapi.NewInlineKeyboardButtonData("Kembali", "help:"+parent)
		}
		rows = append(rows, []tgbotapi.InlineKeyboardButton{back})
	}
	return tgbotapi.NewInlineKeyboardMarkup(rows...)
}
