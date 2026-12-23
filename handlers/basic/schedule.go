package basic

import (
	"context"
	"fmt"
	"strings"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
	"github.com/google/uuid"
)

func HandleSchedule(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	parts := strings.Fields(args)
	if len(parts) < 3 {
		s.Reply(message, i18n.Pick(lang, "Gunakan: `/schedule <jenis> <HH:MM> <url> [nama]`\nJenis: mirror, zip, unzip, mp3, audio, video", "Usage: `/schedule <type> <HH:MM> <url> [name]`\nType: mirror, zip, unzip, mp3, audio, video"))
		return
	}

	taskType := parts[0]
	timeStr := parts[1]
	url := parts[2]
	if !utils.IsValidURL(url) {
		s.Reply(message, i18n.Pick(lang, "❌ URL tidak valid\\. Gunakan link http, https, ftp, atau magnet\\.", "❌ Invalid URL\\. Use an http, https, ftp or magnet link\\."))
		return
	}
	var fileName string
	if len(parts) > 3 {
		fileName = strings.Join(parts[3:], " ")
	}

	if _, _, ok := service.ScheduleTaskType(taskType); !ok {
		s.Reply(message, fmt.Sprintf(i18n.Pick(lang, "Jenis `%s` tidak dikenal\\. Pilihan: mirror, zip, unzip, mp3, audio, video", "Unknown type `%s`\\. Choose from: mirror, zip, unzip, mp3, audio, video"), utils.EscapeMarkdownV2Code(taskType)))
		return
	}

	parsedTime, err := time.Parse("15:04", timeStr)
	if err != nil {
		s.Reply(message, i18n.Pick(lang, "Format jam salah\\. Gunakan HH:MM \\(24 jam\\)", "Invalid time\\. Use HH:MM \\(24\\-hour\\)"))
		return
	}

	now := time.Now()
	scheduledAt := time.Date(now.Year(), now.Month(), now.Day(), parsedTime.Hour(), parsedTime.Minute(), 0, 0, now.Location())
	if scheduledAt.Before(now) {
		scheduledAt = scheduledAt.Add(24 * time.Hour)
	}

	quality := ""
	if taskType == "video" {
		quality = s.Settings.Quality()
	}

	st := domain.ScheduledTask{
		ID:          uuid.New().String(),
		TaskType:    taskType,
		URL:         url,
		FileName:    fileName,
		ChatID:      message.Chat.ID,
		UserID:      message.From.ID,
		Zip:         taskType == "zip",
		Unzip:       taskType == "unzip",
		Password:    "",
		Quality:     quality,
		ScheduledAt: scheduledAt.UTC().Format(time.RFC3339),
		Status:      "pending",
	}

	if err := s.DB.SaveScheduled(context.Background(), st); err != nil {
		s.Reply(message, i18n.Pick(lang, "Gagal menyimpan jadwal", "Could not save the schedule"))
		return
	}

	s.Reply(message, fmt.Sprintf(i18n.Pick(lang, "Task dijadwalkan untuk %s", "Task scheduled for %s"), scheduledAt.Format("Mon Jan 2 15:04")))
}
