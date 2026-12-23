package utils

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func ProgressBar(progress float64, width int) string {
	if width <= 0 {
		width = 10
	}

	filled := int(progress / 100 * float64(width))
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}

	empty := width - filled

	filledChar := "■"
	emptyChar := "□"

	bar := strings.Repeat(filledChar, filled) + strings.Repeat(emptyChar, empty)
	return fmt.Sprintf("[%s] %.1f%%", bar, progress)
}

func FormatBytes(bytes int64) string {
	if bytes < 0 {
		return "0 B"
	}
	return FormatBytesUint64(uint64(bytes))
}

func FormatBytesUint64(bytes uint64) string {
	const (
		KB uint64 = 1024
		MB        = KB * 1024
		GB        = MB * 1024
		TB        = GB * 1024
	)

	switch {
	case bytes >= TB:
		return fmt.Sprintf("%.2f TB", float64(bytes)/float64(TB))
	case bytes >= GB:
		return fmt.Sprintf("%.2f GB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.2f MB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.2f KB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

func FormatSpeed(bytesPerSec int64) string {
	return FormatBytes(bytesPerSec) + "/s"
}

func FormatDuration(d time.Duration) string {
	if d < 0 {
		return "∞"
	}

	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60

	if hours > 0 {
		return fmt.Sprintf("%dh %dm %ds", hours, minutes, seconds)
	}
	if minutes > 0 {
		return fmt.Sprintf("%dm %ds", minutes, seconds)
	}
	return fmt.Sprintf("%ds", seconds)
}

func EscapeMarkdownV2(text string) string {
	reserved := "_*[]()~`>#+-=|{}.!\\"
	var result strings.Builder
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		char := runes[i]

		if char == '\\' && i+1 < len(runes) {
			next := runes[i+1]
			if strings.ContainsRune(reserved, next) {
				result.WriteRune('\\')
				result.WriteRune(next)
				i++
				continue
			}
		}

		if strings.ContainsRune(reserved, char) {
			result.WriteRune('\\')
			result.WriteRune(char)
		} else {
			result.WriteRune(char)
		}
	}
	return result.String()
}

func EscapeMarkdownV2Code(text string) string {
	replacer := strings.NewReplacer(
		"`", "\\`",
		"\\", "\\\\",
	)
	return replacer.Replace(text)
}

func TruncateString(s string, maxLen int) string {
	letters := []rune(s)
	if len(letters) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return string(letters[:maxLen])
	}
	return string(letters[:maxLen-1]) + "…"
}

func StatusEmoji(status string) string {
	switch status {
	case "queued":
		return "⏳"
	case "downloading":
		return "📥"
	case "fetching":
		return "🌩️"
	case "extracting":
		return "📂"
	case "zipping":
		return "🗜️"
	case "uploading":
		return "📤"
	case "completed":
		return "✅"
	case "failed":
		return "❌"
	case "cancelled":
		return "🚫"
	default:
		return "❓"
	}
}

func FormatStatus(status string) string {
	if status == "" {
		return ""
	}
	return strings.ToUpper(status[:1]) + status[1:]
}

// ParseBytesString reads "1.5GB" or "1.5GiB". Both use steps of 1024, like FormatBytes.
func ParseBytesString(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}

	mult := int64(1)
	suffixes := map[string]int64{
		"kib": 1024,
		"mib": 1024 * 1024,
		"gib": 1024 * 1024 * 1024,
		"tib": 1024 * 1024 * 1024 * 1024,
		"ki":  1024,
		"mi":  1024 * 1024,
		"gi":  1024 * 1024 * 1024,
		"ti":  1024 * 1024 * 1024 * 1024,
		"kb":  1024,
		"mb":  1024 * 1024,
		"gb":  1024 * 1024 * 1024,
		"tb":  1024 * 1024 * 1024 * 1024,
		"k":   1024,
		"m":   1024 * 1024,
		"g":   1024 * 1024 * 1024,
		"t":   1024 * 1024 * 1024 * 1024,
		"b":   1,
	}

	lowerS := strings.ToLower(s)
	lowerS = strings.TrimSuffix(lowerS, "/s")
	lowerS = strings.TrimSuffix(lowerS, "/sec")
	if strings.HasSuffix(lowerS, "b/s") {
		lowerS = strings.TrimSuffix(lowerS, "b/s")
		lowerS += "b"
	} else if strings.HasSuffix(lowerS, "bps") {
		lowerS = strings.TrimSuffix(lowerS, "bps")
	}
	lowerS = strings.TrimSpace(lowerS)

	suffixList := []string{"kib", "mib", "gib", "tib", "ki", "mi", "gi", "ti", "kb", "mb", "gb", "tb", "k", "m", "g", "t", "b"}

	for _, suffix := range suffixList {
		if strings.HasSuffix(lowerS, suffix) {
			mult = suffixes[suffix]
			lowerS = strings.TrimSuffix(lowerS, suffix)
			s = strings.TrimSpace(lowerS)
			break
		}
	}

	val, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}

	return int64(val * float64(mult))
}

func ParseInt(s string) int {
	val, _ := strconv.Atoi(s)
	return val
}

func GetLastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) <= n {
		return s
	}

	return strings.Join(lines[len(lines)-n:], "\n")
}
