package basic

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/chart"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

func HandlePing(s *service.BotService, message *tgbotapi.Message) {
	lang := s.GetUserLanguage(message.From.ID)
	start := time.Now()

	msg := tgbotapi.NewMessage(message.Chat.ID, i18n.Pick(lang, "🏓 *Mengukur\\.\\.\\.*", "🏓 *Pinging\\.\\.\\.*"))
	msg.ParseMode = tgbotapi.ModeMarkdownV2
	sentMsg, err := s.Send(msg)
	if err != nil {
		return
	}

	elapsed := time.Since(start)

	text := fmt.Sprintf("🏓 *Pong\\!* `%v`", elapsed.Round(time.Millisecond))
	editMsg := tgbotapi.NewEditMessageText(message.Chat.ID, sentMsg.MessageID, text)
	editMsg.ParseMode = tgbotapi.ModeMarkdownV2
	_, _ = s.Send(editMsg)
}

var (
	speedtestMu     sync.Mutex
	downloadSpeedRe = regexp.MustCompile(`Download:\s+([0-9.]+)\s+Mbit/s`)
	uploadSpeedRe   = regexp.MustCompile(`Upload:\s+([0-9.]+)\s+Mbit/s`)
)

// speedtest runs one test at a time: two at once would share the connection and both be wrong.
func speedtest(lang string) (text string, download, upload float64) {
	if !speedtestMu.TryLock() {
		return i18n.Pick(lang, "⏳ *Speedtest lain sedang berjalan*", "⏳ *Another speedtest is running*"), 0, 0
	}
	defer speedtestMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	output, err := exec.CommandContext(ctx, "speedtest-cli", "--simple").CombinedOutput()
	if err != nil {
		return fmt.Sprintf(i18n.Pick(lang, "❌ *Speedtest Gagal*\n\n`%s`", "❌ *Speedtest Failed*\n\n`%s`"), utils.EscapeMarkdownV2Code(err.Error())), 0, 0
	}

	var result strings.Builder
	result.WriteString(i18n.Pick(lang, "🚀 *Hasil Speedtest*\n\n", "🚀 *Speedtest Result*\n\n"))
	for line := range strings.Lines(strings.TrimSpace(string(output))) {
		fmt.Fprintf(&result, "• `%s`\n", utils.EscapeMarkdownV2Code(strings.TrimSpace(line)))
	}
	if match := downloadSpeedRe.FindSubmatch(output); match != nil {
		download, _ = strconv.ParseFloat(string(match[1]), 64)
	}
	if match := uploadSpeedRe.FindSubmatch(output); match != nil {
		upload, _ = strconv.ParseFloat(string(match[1]), 64)
	}
	return result.String(), download, upload
}

func HandleSpeed(s *service.BotService, message *tgbotapi.Message) {
	lang := s.GetUserLanguage(message.From.ID)
	msg := tgbotapi.NewMessage(message.Chat.ID, i18n.Pick(lang, "🚀 *Menjalankan speedtest\\.\\.\\.*", "🚀 *Running a speedtest\\.\\.\\.*"))
	msg.ParseMode = tgbotapi.ModeMarkdownV2
	sentMsg, err := s.Send(msg)
	if err != nil {
		return
	}

	go func() {
		text, download, upload := speedtest(lang)
		if download == 0 && upload == 0 {
			s.EditMessage(message.Chat.ID, sentMsg.MessageID, text)
			return
		}
		chartBytes, err := chart.GenerateSpeedtestChart(download, upload)
		if err != nil || len(chartBytes) == 0 {
			s.EditMessage(message.Chat.ID, sentMsg.MessageID, text)
			return
		}
		_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(message.Chat.ID, sentMsg.MessageID))

		photo := tgbotapi.NewPhoto(message.Chat.ID, tgbotapi.FileBytes{Name: "speedtest.png", Bytes: chartBytes})
		photo.Caption = text
		photo.ParseMode = tgbotapi.ModeMarkdownV2
		_, _ = s.Send(photo)
	}()
}

// sendWaiting posts an instant "working on it" message for slow commands and
// returns its message ID so the handler can edit it into the real result.
// Returns 0 when the waiting message could not be sent.
func sendWaiting(s *service.BotService, chatID int64, text string) int {
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = tgbotapi.ModeMarkdownV2
	sent, err := s.Send(msg)
	if err != nil {
		return 0
	}
	return sent.MessageID
}

// finishWaiting edits the waiting message into the final text, or sends a new
// message when there is no waiting message to edit.
func finishWaiting(s *service.BotService, chatID int64, waitingID int, text string) {
	if waitingID != 0 {
		edit := tgbotapi.NewEditMessageText(chatID, waitingID, text)
		edit.ParseMode = tgbotapi.ModeMarkdownV2
		if _, err := s.Send(edit); err == nil {
			return
		}
	}
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = tgbotapi.ModeMarkdownV2
	_, _ = s.Send(msg)
}

func HandleSystem(s *service.BotService, message *tgbotapi.Message) {
	if !s.IsAuthorized(message.From.ID) {
		return
	}

	lang := s.GetUserLanguage(message.From.ID)
	waitingID := sendWaiting(s, message.Chat.ID, i18n.Pick(lang, "⏳ *Mengambil data sistem\\.\\.\\.*", "⏳ *Fetching system data\\.\\.\\.*"))

	stats := s.GetSystemStats()
	text := s.FormatSystemStats(lang, stats)

	finishWaiting(s, message.Chat.ID, waitingID, text)
}

func HandleHealth(s *service.BotService, message *tgbotapi.Message) {
	if !s.IsAuthorized(message.From.ID) {
		return
	}

	lang := s.GetUserLanguage(message.From.ID)
	waitingID := sendWaiting(s, message.Chat.ID, i18n.Pick(lang, "⏳ *Memeriksa kesehatan komponen\\.\\.\\.*", "⏳ *Checking component health\\.\\.\\.*"))

	text := s.FormatHealthCheck(lang, s.PerformHealthChecks(lang))

	finishWaiting(s, message.Chat.ID, waitingID, text)
}

// HandleLogs sends the last lines of the log, or all of it for "/logs file".
func HandleLogs(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAdmin(message.From.ID) {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "AKSES DITOLAK", "ACCESS DENIED"), i18n.Pick(lang, "Hanya Admin yang bisa melihat log\\.", "Only an Admin can see the log\\.")))
		return
	}

	logPath := filepath.Join(s.Config.ConfigDir, "zee-mirror.log")
	if args == "file" {
		file := tgbotapi.NewDocument(message.Chat.ID, tgbotapi.FilePath(logPath))
		if _, err := s.Send(file); err != nil {
			s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "GAGAL MENGIRIM", "SEND ERROR"), utils.EscapeMarkdownV2(fmt.Sprintf(i18n.Pick(lang, "Gagal mengirim file: %v", "Could not send the file: %v"), err))))
		}
		return
	}

	lines := 50
	if args != "" {
		n, err := strconv.Atoi(args)
		if err != nil || n < 1 {
			s.Reply(message, i18n.Pick(lang, "⚠️ *Format Salah*\n\nGunakan: `/logs`, `/logs 100`, atau `/logs file`", "⚠️ *Wrong Format*\n\nUsage: `/logs`, `/logs 100` or `/logs file`"))
			return
		}
		lines = n
	}
	text, err := logTail(logPath, lines)
	if err != nil {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "GAGAL MEMBACA", "READ ERROR"), utils.EscapeMarkdownV2(fmt.Sprintf(i18n.Pick(lang, "Gagal membaca log: %v", "Could not read the log: %v"), err))))
		return
	}
	if text == "" {
		s.Reply(message, i18n.Pick(lang, "Log masih kosong\\.", "The log is still empty\\."))
		return
	}
	s.Reply(message, "```\n"+utils.EscapeMarkdownV2Code(text)+"\n```")
}

// logTail returns the last lines of a file, as many as fit in one Telegram message (4096 characters).
func logTail(path string, lines int) (string, error) {
	const limit = 3900
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}

	start := max(0, info.Size()-limit)
	data, err := io.ReadAll(io.NewSectionReader(file, start, limit))
	if err != nil {
		return "", err
	}
	text := string(data)
	if start > 0 { // most likely in the middle of a line
		_, text, _ = strings.Cut(text, "\n")
	}
	return utils.GetLastLines(strings.TrimSpace(text), lines), nil
}
