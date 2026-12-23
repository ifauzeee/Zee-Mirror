package service

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"time"

	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"
	"zee-mirror/plugins/torrent"

	"github.com/shirou/gopsutil/v4/mem"
)

type SystemStats struct {
	StartTime   time.Time
	Uptime      time.Duration
	MemoryUsage float64
	DiskUsage   float64
	MemoryTotal uint64
	MemoryUsed  uint64
	DiskTotal   uint64
	DiskUsed    uint64
	GoRoutines  int
	ActiveTasks int
	QueuedTasks int
}

var botStartTime = time.Now()

func (s *BotService) GetSystemStats() SystemStats {
	stats := SystemStats{
		StartTime:   botStartTime,
		Uptime:      time.Since(botStartTime),
		GoRoutines:  runtime.NumGoroutine(),
		ActiveTasks: len(s.TaskManager.GetActiveTasks()),
	}

	if memory, err := mem.VirtualMemory(); err == nil {
		stats.MemoryUsed, stats.MemoryTotal, stats.MemoryUsage = memory.Used, memory.Total, memory.UsedPercent
	}
	storage := s.diskStats()
	stats.DiskUsed, stats.DiskTotal, stats.DiskUsage = storage.Used, storage.Total, storage.UsedPercent

	stats.QueuedTasks = s.TaskManager.Queue.Count()

	return stats
}

func (s *BotService) FormatSystemStats(lang string, stats SystemStats) string {
	var content strings.Builder

	content.WriteString(i18n.Pick(lang, "⏱️ *BOT*\n", "⏱️ *RUNTIME*\n"))
	fmt.Fprintf(&content, i18n.Pick(lang, "• Berjalan selama: `%s`\n", "• Uptime: `%s`\n"), utils.EscapeMarkdownV2(formatUptime(stats.Uptime)))
	fmt.Fprintf(&content, i18n.Pick(lang, "• Mulai: `%s`\n", "• Started: `%s`\n"), utils.EscapeMarkdownV2(stats.StartTime.Format("02 Jan 15:04")))
	fmt.Fprintf(&content, "• Goroutines: `%d`\n\n", stats.GoRoutines)

	content.WriteString(i18n.Pick(lang, "📥 *TASK*\n", "📥 *TASKS*\n"))
	fmt.Fprintf(&content, i18n.Pick(lang, "• Aktif: `%d`\n", "• Active: `%d`\n"), stats.ActiveTasks)
	fmt.Fprintf(&content, i18n.Pick(lang, "• Antrean: `%d`\n\n", "• Queued: `%d`\n\n"), stats.QueuedTasks)

	content.WriteString(i18n.Pick(lang, "💾 *MEMORI*\n", "💾 *MEMORY*\n"))
	memBar := createUsageBar(stats.MemoryUsage, 12)
	fmt.Fprintf(&content, i18n.Pick(lang, "• Terpakai: `%s / %s`\n", "• Used: `%s / %s`\n"),
		utils.EscapeMarkdownV2(utils.FormatBytesUint64(stats.MemoryUsed)),
		utils.EscapeMarkdownV2(utils.FormatBytesUint64(stats.MemoryTotal)))
	fmt.Fprintf(&content, "%s\n\n", utils.EscapeMarkdownV2(memBar))

	content.WriteString(i18n.Pick(lang, "💿 *DISK*\n", "💿 *DISK STORAGE*\n"))
	diskBar := createUsageBar(stats.DiskUsage, 12)
	fmt.Fprintf(&content, i18n.Pick(lang, "• Terpakai: `%s / %s`\n", "• Used: `%s / %s`\n"),
		utils.EscapeMarkdownV2(utils.FormatBytesUint64(stats.DiskUsed)),
		utils.EscapeMarkdownV2(utils.FormatBytesUint64(stats.DiskTotal)))
	content.WriteString(utils.EscapeMarkdownV2(diskBar))

	return ProfessionalMessage(i18n.Pick(lang, "SUMBER DAYA SISTEM", "SYSTEM RESOURCES"), content.String())
}

func formatUptime(d time.Duration) string {
	days := int(d.Hours() / 24)
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60

	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, minutes)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	return fmt.Sprintf("%dm %ds", minutes, int(d.Seconds())%60)
}

func createUsageBar(percentage float64, width int) string {
	filled := int(percentage * float64(width) / 100)
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}

	bar := strings.Repeat("█", filled) + strings.Repeat("░", width-filled)

	icon := "🟢"
	if percentage > 70 {
		icon = "🟡"
	}
	if percentage > 90 {
		icon = "🔴"
	}

	return fmt.Sprintf("%s %s %.1f%%", icon, bar, percentage)
}

type HealthCheck struct {
	Name    string
	Status  string
	Message string
	Healthy bool
}

// Aria2Version asks the running aria2 for its version.
func (s *BotService) Aria2Version() (string, error) {
	if engine, ok := s.TaskManager.Aria2Engine.(*torrent.Aria2Engine); ok && engine.RPC != nil {
		return engine.RPC.GetVersion()
	}
	return "unknown", nil
}

func (s *BotService) PerformHealthChecks(lang string) []HealthCheck {
	var checks []HealthCheck

	aria2Check := HealthCheck{Name: "Aria2"}
	if version, err := s.Aria2Version(); err == nil {
		aria2Check.Status = IconOK
		aria2Check.Message = i18n.Pick(lang, "Berjalan, versi ", "Running, version ") + version
		aria2Check.Healthy = true
	} else {
		aria2Check.Status = IconError
		aria2Check.Message = i18n.Pick(lang, "Tidak menjawab", "Not answering")
	}
	checks = append(checks, aria2Check)

	rcloneCheck := HealthCheck{Name: "Rclone"}
	if _, err := os.Stat(s.TaskManager.ConfigDir + "/rclone.conf"); err == nil {
		rcloneCheck.Status = IconOK
		rcloneCheck.Message = i18n.Pick(lang, "File konfigurasi ada", "Config file found")
		rcloneCheck.Healthy = true
	} else {
		rcloneCheck.Status = IconError
		rcloneCheck.Message = i18n.Pick(lang, "File konfigurasi tidak ada", "Config file missing")
		rcloneCheck.Healthy = false
	}
	checks = append(checks, rcloneCheck)

	diskCheck := HealthCheck{Name: i18n.Pick(lang, "Ruang Disk", "Disk Space")}
	diskUsage := s.diskStats().UsedPercent
	switch {
	case diskUsage < 85:
		diskCheck.Status = IconOK
		diskCheck.Message = fmt.Sprintf(i18n.Pick(lang, "%.1f%% terpakai", "%.1f%% used"), diskUsage)
		diskCheck.Healthy = true
	case diskUsage < 95:
		diskCheck.Status = "⚠️ WARNING"
		diskCheck.Message = fmt.Sprintf(i18n.Pick(lang, "%.1f%% terpakai, hampir penuh", "%.1f%% used, running low"), diskUsage)
		diskCheck.Healthy = true
	default:
		diskCheck.Status = "❌ CRITICAL"
		diskCheck.Message = fmt.Sprintf(i18n.Pick(lang, "%.1f%% terpakai, sangat penuh!", "%.1f%% used, almost full!"), diskUsage)
		diskCheck.Healthy = false
	}
	checks = append(checks, diskCheck)

	dbCheck := HealthCheck{Name: "Database"}
	ctx := context.Background()
	if err := s.DB.Ping(ctx); err == nil {
		dbCheck.Status = IconOK
		dbCheck.Message = i18n.Pick(lang, "Terhubung", "Connected")
		dbCheck.Healthy = true
	} else {
		dbCheck.Status = IconError
		dbCheck.Message = i18n.Pick(lang, "Database bermasalah", "Database error")
		dbCheck.Healthy = false
	}
	checks = append(checks, dbCheck)

	dlCheck := HealthCheck{Name: i18n.Pick(lang, "Folder Download", "Download Folder")}
	if info, err := os.Stat(s.Config.DownloadDir); err == nil && info.IsDir() {
		dlCheck.Status = IconOK
		dlCheck.Message = i18n.Pick(lang, "Folder bisa dibuka", "Folder is accessible")
		dlCheck.Healthy = true
	} else {
		dlCheck.Status = IconError
		dlCheck.Message = i18n.Pick(lang, "Folder tidak bisa dibuka", "Folder is not accessible")
		dlCheck.Healthy = false
	}
	checks = append(checks, dlCheck)

	return checks
}

func (s *BotService) FormatHealthCheck(lang string, checks []HealthCheck) string {
	var content strings.Builder

	allHealthy := true
	for _, c := range checks {
		if !c.Healthy {
			allHealthy = false
			break
		}
	}

	status := i18n.Pick(lang, "🟢 *SEMUA NORMAL*", "🟢 *ALL NORMAL*")
	if !allHealthy {
		status = i18n.Pick(lang, "🔴 *ADA MASALAH*", "🔴 *PROBLEMS FOUND*")
	}

	fmt.Fprintf(&content, "STATUS: %s\n%s\n\n", status, CompactSeparator)

	for _, c := range checks {
		icon := "✅"
		if !c.Healthy {
			if strings.Contains(c.Status, "WARNING") {
				icon = "⚠️"
			} else {
				icon = "❌"
			}
		}

		fmt.Fprintf(&content, "%s *%s*\n", icon, utils.EscapeMarkdownV2(c.Name))
		fmt.Fprintf(&content, "└ _%s_\n", utils.EscapeMarkdownV2(c.Message))
	}

	fmt.Fprintf(&content, i18n.Pick(lang, "\n%s\n🕐 Diperiksa: `%s`", "\n%s\n🕐 Checked: `%s`"), CompactSeparator, utils.EscapeMarkdownV2(time.Now().Format("15:04:05")))

	return ProfessionalMessage(i18n.Pick(lang, "PEMERIKSAAN KESEHATAN", "HEALTH CHECK"), content.String())
}

func (s *BotService) StartResourceMonitor() {
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()

		for {
			select {
			case <-s.TaskManager.ShutdownChan:
				return
			case <-ticker.C:
				s.checkResourceAlerts()
			}
		}
	}()

	slog.Info("Resource monitoring started")
}

func (s *BotService) checkResourceAlerts() {
	if s.Notifications == nil {
		return
	}
	stats, lang := s.GetSystemStats(), s.GetUserLanguage(s.Config.OwnerID)
	s.Notifications.AlertDiskUsage(lang, stats.DiskUsage, s.Config.DownloadDir)
	s.Notifications.AlertMemoryUsage(lang, stats.MemoryUsage)
}
