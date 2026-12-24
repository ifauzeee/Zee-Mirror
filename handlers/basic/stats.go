package basic

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/chart"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

const (
	CmdRefresh = "refresh"
)

type UserStats = domain.UserStats
type DailyStats = domain.DailyStats

func HandleStats(s *service.BotService, message *tgbotapi.Message) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAuthorized(message.From.ID) {
		return
	}

	waitingID := sendWaiting(s, message.Chat.ID, i18n.Pick(lang, "⏳ *Menghitung statistik\\.\\.\\.*", "⏳ *Crunching the statistics\\.\\.\\.*"))

	ctx := context.Background()
	stats, err := s.DB.GetBotStats(ctx)
	if err != nil {
		finishWaiting(s, message.Chat.ID, waitingID, i18n.Pick(lang, "❌ *Gagal mengambil statistik*", "❌ *Could not load the statistics*"))
		return
	}

	userStats, _ := s.DB.GetUserStats(ctx, message.From.ID)
	dailyStats, _ := s.DB.GetTodayStats(ctx)
	userDailyStats, _ := s.DB.GetUserTodayStats(ctx, message.From.ID)
	weeklyStats, _ := s.DB.GetWeeklyStats(ctx)

	slog.Info("Generating stats", "userID", message.From.ID)

	text := FormatStatsMessage(lang, stats, userStats, dailyStats, userDailyStats)

	keyboard := GetStatsKeyboard(lang)

	chartBytes, err := chart.GenerateWeeklyStatsChart(weeklyStats)
	if err == nil && len(chartBytes) > 0 {
		msg := tgbotapi.NewPhoto(message.Chat.ID, tgbotapi.FileBytes{Name: "stats.png", Bytes: chartBytes})
		msg.Caption = text
		msg.ParseMode = tgbotapi.ModeMarkdownV2
		msg.ReplyMarkup = keyboard

		if waitingID != 0 {
			_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(message.Chat.ID, waitingID))
		}
		sentMsg, err := s.Send(msg)
		if err != nil {
			slog.Error("Error sending stats photo", "error", err, "userID", message.From.ID)

			fallbackMsg := tgbotapi.NewMessage(message.Chat.ID, text)
			fallbackMsg.ParseMode = tgbotapi.ModeMarkdownV2
			fallbackMsg.ReplyMarkup = keyboard
			if sentTextMsg, err := s.Send(fallbackMsg); err == nil {
				s.AutoDeleteMessage(message.Chat.ID, sentTextMsg.MessageID, 60*time.Second)
			}
		} else {
			s.AutoDeleteMessage(message.Chat.ID, sentMsg.MessageID, 60*time.Second)
		}
	} else {
		if waitingID != 0 {
			_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(message.Chat.ID, waitingID))
		}
		msg := tgbotapi.NewMessage(message.Chat.ID, text)
		msg.ParseMode = tgbotapi.ModeMarkdownV2
		msg.ReplyMarkup = keyboard
		sentMsg, err := s.Send(msg)
		if err != nil {
			slog.Error("Error sending stats message", "error", err, "userID", message.From.ID)
			msg.ParseMode = ""
			msg.Text = i18n.Pick(lang, "❌ Gagal menampilkan statistik\n\nTotal task: ", "❌ Could not show the statistics\n\nTotal tasks: ") + fmt.Sprint(getIntValue(stats, "total_tasks"))
			_, _ = s.Send(msg)
		} else {
			s.AutoDeleteMessage(message.Chat.ID, sentMsg.MessageID, 60*time.Second)
		}
	}
}

func GetStatsKeyboard(lang string) tgbotapi.InlineKeyboardMarkup {
	btn := tgbotapi.NewInlineKeyboardButtonData
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(btn(i18n.Pick(lang, "Statistik Saya", "My Statistics"), "stats:my"), btn(i18n.Pick(lang, "Hari Ini", "Today"), "stats:today")),
		tgbotapi.NewInlineKeyboardRow(btn(i18n.Pick(lang, "Mingguan", "Weekly"), "stats:weekly"), btn(i18n.Pick(lang, "Bulanan", "Monthly"), "stats:monthly")),
		tgbotapi.NewInlineKeyboardRow(btn(i18n.Pick(lang, "Perbarui", "Refresh"), "stats:"+CmdRefresh), btn(i18n.Pick(lang, "Tutup", "Close"), "stats:"+CmdClose)),
	)
}

// statsKeyboardFor adds a way back to the menu. It is left out below a chart: the menu is a text message.
func statsKeyboardFor(lang string, message *tgbotapi.Message) tgbotapi.InlineKeyboardMarkup {
	kb := GetStatsKeyboard(lang)
	if message.Photo == nil {
		kb.InlineKeyboard = append(kb.InlineKeyboard, tgbotapi.NewInlineKeyboardRow(menuButton))
	}
	return kb
}

func FormatStatsMessage(lang string, stats map[string]interface{}, userStats *UserStats, dailyStats *DailyStats, userDailyStats *DailyStats) string {
	var text strings.Builder

	text.WriteString(i18n.Pick(lang, "📊 *STATISTIK BOT*\n", "📊 *BOT STATISTICS*\n"))
	text.WriteString("━━━━━━━━━━━━━━━━━━━━━━\n\n")

	totalTasks := getIntValue(stats, "total_tasks")
	completedTasks := getIntValue(stats, "completed_tasks")
	failedTasks := getIntValue(stats, "failed_tasks")
	totalBandwidth := getInt64Value(stats, "total_bandwidth")

	text.WriteString(i18n.Pick(lang, "🌐 *SEMUA PENGGUNA*\n", "🌐 *ALL USERS*\n"))
	fmt.Fprintf(&text, i18n.Pick(lang, "📥 Total task: `%d`\n", "📥 Total tasks: `%d`\n"), totalTasks)
	fmt.Fprintf(&text, i18n.Pick(lang, "✅ Selesai: `%d`\n", "✅ Completed: `%d`\n"), completedTasks)
	fmt.Fprintf(&text, i18n.Pick(lang, "❌ Gagal: `%d`\n", "❌ Failed: `%d`\n"), failedTasks)
	fmt.Fprintf(&text, i18n.Pick(lang, "📊 Tingkat keberhasilan: `%.1f%%`\n", "📊 Success rate: `%.1f%%`\n"), calculateSuccessRate(completedTasks, totalTasks))
	fmt.Fprintf(&text, "📈 Bandwidth: `%s`\n\n", utils.EscapeMarkdownV2Code(utils.FormatBytes(totalBandwidth)))

	if dailyStats != nil {
		text.WriteString(i18n.Pick(lang, "📅 *HARI INI \\(SEMUA\\)*\n", "📅 *TODAY \\(ALL USERS\\)*\n"))
		fmt.Fprintf(&text, i18n.Pick(lang, "📥 Task: `%d`\n", "📥 Tasks: `%d`\n"), dailyStats.TotalTasks)
		fmt.Fprintf(&text, i18n.Pick(lang, "✅ Selesai: `%d`\n", "✅ Completed: `%d`\n"), dailyStats.CompletedTasks)
		fmt.Fprintf(&text, "📈 Bandwidth: `%s`\n\n", utils.EscapeMarkdownV2Code(utils.FormatBytes(dailyStats.TotalBandwidth)))
	}

	if userDailyStats != nil && userDailyStats.TotalTasks > 0 {
		text.WriteString(i18n.Pick(lang, "👤 *SAYA HARI INI*\n", "👤 *MY TODAY*\n"))
		fmt.Fprintf(&text, i18n.Pick(lang, "📥 Task: `%d`\n", "📥 Tasks: `%d`\n"), userDailyStats.TotalTasks)
		fmt.Fprintf(&text, "📊 Bandwidth: `%s`\n\n", utils.EscapeMarkdownV2Code(utils.FormatBytes(userDailyStats.TotalBandwidth)))
	}

	if userStats != nil {
		text.WriteString(i18n.Pick(lang, "👤 *SAYA SEJAK AWAL*\n", "👤 *MY TOTAL*\n"))
		fmt.Fprintf(&text, i18n.Pick(lang, "📥 Total task: `%d`\n", "📥 Total tasks: `%d`\n"), userStats.TotalDownloads)
		fmt.Fprintf(&text, "📊 Bandwidth: `%s`\n", utils.EscapeMarkdownV2Code(utils.FormatBytes(userStats.TotalBandwidth)))
		if !userStats.LastActive.IsZero() {
			fmt.Fprintf(&text, i18n.Pick(lang, "🕐 Terakhir aktif: `%s`\n", "🕐 Last active: `%s`\n"), utils.EscapeMarkdownV2Code(userStats.LastActive.Format("15:04")))
		}
	}

	text.WriteString("\n━━━━━━━━━━━━━━━━━━━━━━")
	return text.String()
}

func formatUserStatsDetailed(lang string, stats *UserStats) string {
	if stats == nil {
		return i18n.Pick(lang, "📭 *Belum ada statistik untuk Anda*", "📭 *You have no statistics yet*")
	}

	var text strings.Builder
	text.WriteString(i18n.Pick(lang, "👤 *STATISTIK PENGGUNA*\n", "👤 *USER STATISTICS*\n"))
	text.WriteString("━━━━━━━━━━━━━━━━━━━━━━\n\n")

	text.WriteString(i18n.Pick(lang, "🆔 *DATA PENGGUNA*\n", "🆔 *USER INFO*\n"))
	fmt.Fprintf(&text, i18n.Pick(lang, "👤 Nama: @%s\n", "👤 Name: @%s\n"), utils.EscapeMarkdownV2(stats.Username))
	fmt.Fprintf(&text, "🆔 ID: `%d`\n", stats.UserID)
	if !stats.LastActive.IsZero() {
		fmt.Fprintf(&text, i18n.Pick(lang, "🕐 Terakhir aktif: `%s`\n", "🕐 Last active: `%s`\n"), utils.EscapeMarkdownV2Code(stats.LastActive.Format("02 Jan 15:04")))
	}
	text.WriteString("\n")

	text.WriteString(i18n.Pick(lang, "📊 *AKTIVITAS*\n", "📊 *ACTIVITY*\n"))
	fmt.Fprintf(&text, i18n.Pick(lang, "📥 Total task: `%d`\n", "📥 Total tasks: `%d`\n"), stats.TotalDownloads)
	fmt.Fprintf(&text, i18n.Pick(lang, "✅ Selesai: `%d`\n", "✅ Completed: `%d`\n"), stats.SuccessfulTasks)
	fmt.Fprintf(&text, i18n.Pick(lang, "❌ Gagal: `%d`\n", "❌ Failed: `%d`\n"), stats.FailedTasks)
	fmt.Fprintf(&text, "📈 Bandwidth: `%s`\n", utils.EscapeMarkdownV2Code(utils.FormatBytes(stats.TotalBandwidth)))

	text.WriteString("\n━━━━━━━━━━━━━━━━━━━━━━")
	return text.String()
}

func formatDailyStatsDetailed(lang string, stats *DailyStats, title string, userStats *DailyStats) string {
	if stats == nil {
		return i18n.Pick(lang, "📭 *Belum ada statistik*", "📭 *No statistics yet*")
	}

	var text strings.Builder
	fmt.Fprintf(&text, i18n.Pick(lang, "📅 *STATISTIK %s*\n", "📅 *STATISTICS: %s*\n"), strings.ToUpper(utils.EscapeMarkdownV2(title)))
	text.WriteString("━━━━━━━━━━━━━━━━━━━━━━\n\n")

	fmt.Fprintf(&text, "📆 *%s*\n\n", stats.Date.Format("02 Jan 2006"))

	text.WriteString(i18n.Pick(lang, "🌐 *SEMUA PENGGUNA*\n", "🌐 *ALL USERS*\n"))
	fmt.Fprintf(&text, i18n.Pick(lang, "📥 Total task: `%d`\n", "📥 Total tasks: `%d`\n"), stats.TotalTasks)
	fmt.Fprintf(&text, i18n.Pick(lang, "✅ Selesai: `%d`\n", "✅ Completed: `%d`\n"), stats.CompletedTasks)
	fmt.Fprintf(&text, i18n.Pick(lang, "❌ Gagal: `%d`\n", "❌ Failed: `%d`\n"), stats.FailedTasks)
	fmt.Fprintf(&text, i18n.Pick(lang, "📊 Tingkat keberhasilan: `%.1f%%`\n", "📊 Success rate: `%.1f%%`\n"), calculateSuccessRate(stats.CompletedTasks, stats.TotalTasks))
	fmt.Fprintf(&text, "📈 Bandwidth: `%s`\n", utils.EscapeMarkdownV2Code(utils.FormatBytes(stats.TotalBandwidth)))

	if userStats != nil {
		text.WriteString(i18n.Pick(lang, "\n👤 *AKTIVITAS ANDA HARI INI*\n", "\n👤 *YOUR ACTIVITY TODAY*\n"))
		fmt.Fprintf(&text, i18n.Pick(lang, "📥 Total task: `%d`\n", "📥 Total tasks: `%d`\n"), userStats.TotalTasks)
		fmt.Fprintf(&text, i18n.Pick(lang, "✅ Selesai: `%d`\n", "✅ Completed: `%d`\n"), userStats.CompletedTasks)
		fmt.Fprintf(&text, i18n.Pick(lang, "❌ Gagal: `%d`\n", "❌ Failed: `%d`\n"), userStats.FailedTasks)
		fmt.Fprintf(&text, "📈 Bandwidth: `%s`\n", utils.EscapeMarkdownV2Code(utils.FormatBytes(userStats.TotalBandwidth)))
	}

	text.WriteString("\n━━━━━━━━━━━━━━━━━━━━━━")
	return text.String()
}

func formatWeeklyStats(lang string, stats []DailyStats) string {
	var text strings.Builder
	text.WriteString(i18n.Pick(lang, "📈 *STATISTIK MINGGUAN*\n", "📈 *WEEKLY STATISTICS*\n"))
	text.WriteString("━━━━━━━━━━━━━━━━━━━━━━\n\n")

	totalTasks := 0
	totalCompleted := 0
	totalFailed := 0

	var totalBandwidth int64

	text.WriteString(i18n.Pick(lang, "🗓️ *7 HARI TERAKHIR*\n", "🗓️ *LAST 7 DAYS*\n"))

	for _, day := range stats {
		totalTasks += day.TotalTasks
		totalCompleted += day.CompletedTasks
		totalFailed += day.FailedTasks
		totalBandwidth += day.TotalBandwidth

		icon := "▫️"
		if day.TotalTasks > 0 {
			icon = "▪️"
		}

		fmt.Fprintf(&text, i18n.Pick(lang, "%s `%s` : %d task\n", "%s `%s` : %d tasks\n"),
			icon,
			day.Date.Format("02/01"),
			day.TotalTasks)
	}

	text.WriteString(i18n.Pick(lang, "\n📊 *RINGKASAN*\n", "\n📊 *SUMMARY*\n"))
	fmt.Fprintf(&text, i18n.Pick(lang, "📥 Total: `%d` task\n", "📥 Total: `%d` tasks\n"), totalTasks)
	fmt.Fprintf(&text, i18n.Pick(lang, "✅ Selesai: `%d`\n", "✅ Completed: `%d`\n"), totalCompleted)
	fmt.Fprintf(&text, "📈 Bandwidth: `%s`\n", utils.EscapeMarkdownV2Code(utils.FormatBytes(totalBandwidth)))

	text.WriteString("\n━━━━━━━━━━━━━━━━━━━━━━")
	return text.String()
}

func formatMonthlyStats(lang string, stats []DailyStats) string {
	var text strings.Builder
	text.WriteString(i18n.Pick(lang, "📉 *STATISTIK BULANAN*\n", "📉 *MONTHLY STATISTICS*\n"))
	text.WriteString("━━━━━━━━━━━━━━━━━━━━━━\n\n")

	totalTasks := 0
	totalCompleted := 0
	totalFailed := 0
	var totalBandwidth int64

	weekStats := make(map[int]struct {
		tasks     int
		completed int
		bandwidth int64
	})

	var weeks []int

	for _, day := range stats {
		totalTasks += day.TotalTasks
		totalCompleted += day.CompletedTasks
		totalFailed += day.FailedTasks
		totalBandwidth += day.TotalBandwidth

		_, week := day.Date.ISOWeek()
		if _, exists := weekStats[week]; !exists {
			weeks = append(weeks, week)
		}

		ws := weekStats[week]
		ws.tasks += day.TotalTasks
		ws.completed += day.CompletedTasks
		ws.bandwidth += day.TotalBandwidth
		weekStats[week] = ws
	}

	text.WriteString(i18n.Pick(lang, "📅 *PER MINGGU*\n", "📅 *PER WEEK*\n"))

	for _, week := range weeks {
		ws := weekStats[week]
		fmt.Fprintf(&text, i18n.Pick(lang, "Minggu %d: `%d` task\n└ `%s`\n", "Week %d: `%d` tasks\n└ `%s`\n"),
			week,
			ws.tasks,
			utils.EscapeMarkdownV2Code(utils.FormatBytes(ws.bandwidth)))
	}

	text.WriteString(i18n.Pick(lang, "\n📊 *RINGKASAN*\n", "\n📊 *SUMMARY*\n"))
	fmt.Fprintf(&text, i18n.Pick(lang, "📥 Total: `%d` task\n", "📥 Total: `%d` tasks\n"), totalTasks)
	fmt.Fprintf(&text, i18n.Pick(lang, "✅ Selesai: `%d`\n", "✅ Completed: `%d`\n"), totalCompleted)
	fmt.Fprintf(&text, "📈 Bandwidth: `%s`\n", utils.EscapeMarkdownV2Code(utils.FormatBytes(totalBandwidth)))

	text.WriteString("\n━━━━━━━━━━━━━━━━━━━━━━")
	return text.String()
}

func HandleStatsCallback(s *service.BotService, callback *tgbotapi.CallbackQuery, parts []string) {
	lang := s.GetUserLanguage(callback.From.ID)
	if len(parts) < 2 {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, ""))
		return
	}

	ctx := context.Background()
	action := parts[1]
	var text string

	switch action {
	case "my":
		userStats, err := s.DB.GetUserStats(ctx, callback.From.ID)
		if err != nil {
			text = i18n.Pick(lang, "❌ *Gagal mengambil statistik Anda*", "❌ *Could not load your statistics*")
		} else {
			text = formatUserStatsDetailed(lang, userStats)
		}

	case "today":
		dailyStats, err := s.DB.GetTodayStats(ctx)
		userDailyStats, _ := s.DB.GetUserTodayStats(ctx, callback.From.ID)
		if err != nil {
			text = i18n.Pick(lang, "❌ *Gagal mengambil statistik hari ini*", "❌ *Could not load today's statistics*")
		} else {
			text = formatDailyStatsDetailed(lang, dailyStats, i18n.Pick(lang, "Hari Ini", "Today"), userDailyStats)
		}

	case "weekly":
		weeklyStats, err := s.DB.GetWeeklyStats(ctx)
		if err != nil {
			text = i18n.Pick(lang, "❌ *Gagal mengambil statistik mingguan*", "❌ *Could not load the weekly statistics*")
		} else {
			text = formatWeeklyStats(lang, weeklyStats)
		}

	case "monthly":
		monthlyStats, err := s.DB.GetMonthlyStats(ctx)
		if err != nil {
			text = i18n.Pick(lang, "❌ *Gagal mengambil statistik bulanan*", "❌ *Could not load the monthly statistics*")
		} else {
			text = formatMonthlyStats(lang, monthlyStats)
		}

	case CmdRefresh:
		stats, _ := s.DB.GetBotStats(ctx)
		userStats, _ := s.DB.GetUserStats(ctx, callback.From.ID)
		dailyStats, _ := s.DB.GetTodayStats(ctx)
		userDailyStats, _ := s.DB.GetUserTodayStats(ctx, callback.From.ID)
		text = FormatStatsMessage(lang, stats, userStats, dailyStats, userDailyStats)

	case CmdClose:
		deleteMsg := tgbotapi.NewDeleteMessage(callback.Message.Chat.ID, callback.Message.MessageID)
		_, _ = s.Bot.Request(deleteMsg)
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "Ditutup", "Closed")))
		return
	}

	_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, ""))
	if text != "" {
		kb := statsKeyboardFor(lang, callback.Message)
		if callback.Message.Photo != nil {
			editMsg := tgbotapi.NewEditMessageCaption(callback.Message.Chat.ID, callback.Message.MessageID, text)
			editMsg.ParseMode = tgbotapi.ModeMarkdownV2
			editMsg.ReplyMarkup = &kb
			_, _ = s.Send(editMsg)
		} else {
			editMsg := tgbotapi.NewEditMessageText(callback.Message.Chat.ID, callback.Message.MessageID, text)
			editMsg.ParseMode = tgbotapi.ModeMarkdownV2
			editMsg.ReplyMarkup = &kb
			_, _ = s.Send(editMsg)
		}
	}
}

func calculateSuccessRate(completed, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(completed) / float64(total) * 100
}

func getIntValue(m map[string]interface{}, key string) int {
	if v, ok := m[key]; ok {
		switch val := v.(type) {
		case int:
			return val
		case int64:
			return int(val)
		case float64:
			return int(val)
		}
	}
	return 0
}

func getInt64Value(m map[string]interface{}, key string) int64 {
	if v, ok := m[key]; ok {
		switch val := v.(type) {
		case int64:
			return val
		case int:
			return int64(val)
		case float64:
			return int64(val)
		}
	}
	return 0
}
