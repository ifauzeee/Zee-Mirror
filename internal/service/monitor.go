package service

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"time"

	"zee-mirror/pkg/utils"
	"zee-mirror/plugins/torrent"

	"github.com/shirou/gopsutil/v3/mem"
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

func (s *BotService) FormatSystemStats(stats SystemStats) string {
	var content strings.Builder

	content.WriteString("⏱️ *RUNTIME*\n")
	fmt.Fprintf(&content, "• Uptime: `%s`\n", utils.EscapeMarkdownV2(formatUptime(stats.Uptime)))
	fmt.Fprintf(&content, "• Started: `%s`\n", utils.EscapeMarkdownV2(stats.StartTime.Format("02 Jan 15:04")))
	fmt.Fprintf(&content, "• Goroutines: `%d`\n\n", stats.GoRoutines)

	content.WriteString("📥 *TASKS*\n")
	fmt.Fprintf(&content, "• Active: `%d`\n", stats.ActiveTasks)
	fmt.Fprintf(&content, "• Queued: `%d`\n\n", stats.QueuedTasks)

	content.WriteString("💾 *MEMORY USAGE*\n")
	memBar := createUsageBar(stats.MemoryUsage, 12)
	fmt.Fprintf(&content, "• Used: `%s / %s`\n",
		utils.EscapeMarkdownV2(utils.FormatBytesUint64(stats.MemoryUsed)),
		utils.EscapeMarkdownV2(utils.FormatBytesUint64(stats.MemoryTotal)))
	fmt.Fprintf(&content, "%s\n\n", utils.EscapeMarkdownV2(memBar))

	content.WriteString("💿 *DISK STORAGE*\n")
	diskBar := createUsageBar(stats.DiskUsage, 12)
	fmt.Fprintf(&content, "• Used: `%s / %s`\n",
		utils.EscapeMarkdownV2(utils.FormatBytesUint64(stats.DiskUsed)),
		utils.EscapeMarkdownV2(utils.FormatBytesUint64(stats.DiskTotal)))
	content.WriteString(utils.EscapeMarkdownV2(diskBar))

	return ProfessionalMessage("SYSTEM RESOURCES", content.String())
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

func (s *BotService) PerformHealthChecks() []HealthCheck {
	var checks []HealthCheck

	aria2Check := HealthCheck{Name: "Aria2"}
	if version, err := s.Aria2Version(); err == nil {
		aria2Check.Status = IconOK
		aria2Check.Message = "Running, version " + version
		aria2Check.Healthy = true
	} else {
		aria2Check.Status = IconError
		aria2Check.Message = "Not answering"
	}
	checks = append(checks, aria2Check)

	rcloneCheck := HealthCheck{Name: "Rclone"}
	if _, err := os.Stat(s.TaskManager.ConfigDir + "/rclone.conf"); err == nil {
		rcloneCheck.Status = IconOK
		rcloneCheck.Message = "Config file found"
		rcloneCheck.Healthy = true
	} else {
		rcloneCheck.Status = IconError
		rcloneCheck.Message = "Config file missing"
		rcloneCheck.Healthy = false
	}
	checks = append(checks, rcloneCheck)

	diskCheck := HealthCheck{Name: "Disk Space"}
	diskUsage := s.diskStats().UsedPercent
	switch {
	case diskUsage < 85:
		diskCheck.Status = IconOK
		diskCheck.Message = fmt.Sprintf("%.1f%% used", diskUsage)
		diskCheck.Healthy = true
	case diskUsage < 95:
		diskCheck.Status = "⚠️ WARNING"
		diskCheck.Message = fmt.Sprintf("%.1f%% used - Low space", diskUsage)
		diskCheck.Healthy = true
	default:
		diskCheck.Status = "❌ CRITICAL"
		diskCheck.Message = fmt.Sprintf("%.1f%% used - Very low!", diskUsage)
		diskCheck.Healthy = false
	}
	checks = append(checks, diskCheck)

	dbCheck := HealthCheck{Name: "Database"}
	ctx := context.Background()
	if err := s.DB.Ping(ctx); err == nil {
		dbCheck.Status = IconOK
		dbCheck.Message = "Connection OK"
		dbCheck.Healthy = true
	} else {
		dbCheck.Status = IconError
		dbCheck.Message = "Database error"
		dbCheck.Healthy = false
	}
	checks = append(checks, dbCheck)

	dlCheck := HealthCheck{Name: "Download Dir"}
	if info, err := os.Stat(s.Config.DownloadDir); err == nil && info.IsDir() {
		dlCheck.Status = IconOK
		dlCheck.Message = "Directory accessible"
		dlCheck.Healthy = true
	} else {
		dlCheck.Status = IconError
		dlCheck.Message = "Directory not accessible"
		dlCheck.Healthy = false
	}
	checks = append(checks, dlCheck)

	return checks
}

func (s *BotService) FormatHealthCheck(checks []HealthCheck) string {
	var content strings.Builder

	allHealthy := true
	for _, c := range checks {
		if !c.Healthy {
			allHealthy = false
			break
		}
	}

	status := "🟢 *SYSTEMS NORMAL*"
	if !allHealthy {
		status = "🔴 *ISSUES DETECTED*"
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

	fmt.Fprintf(&content, "\n%s\n🕐 Checked: `%s`", CompactSeparator, utils.EscapeMarkdownV2(time.Now().Format("15:04:05")))

	return ProfessionalMessage("HEALTH CHECK", content.String())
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
	stats := s.GetSystemStats()
	s.Notifications.AlertDiskUsage(stats.DiskUsage, s.Config.DownloadDir)
	s.Notifications.AlertMemoryUsage(stats.MemoryUsage)
}
