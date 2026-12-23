package drive

import (
	"bufio"
	"context"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"zee-mirror/internal/config"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/downloader"
	"zee-mirror/pkg/netguard"
	"zee-mirror/pkg/utils"
	"zee-mirror/plugins/registry"
)

func init() {
	registry.RegisterDownloadEngine("drive", func(cfg *config.Config) downloader.DownloadEngine {
		return NewEngine(cfg)
	})
}

type Engine struct {
	Config *config.Config
}

func NewEngine(cfg *config.Config) *Engine {
	return &Engine{Config: cfg}
}

// CanHandle claims Google Drive URLs with an extractable file/folder ID.
// URLs without an ID fall through to the default engine (previous aria2 fallback).
func (e *Engine) CanHandle(url string) bool {
	if !strings.Contains(url, "drive.google.com") && !strings.Contains(url, "docs.google.com") && !strings.Contains(url, "drive.usercontent.google.com") {
		return false
	}
	id, _ := ExtractDriveID(url)
	return id != ""
}

func (e *Engine) Download(ctx context.Context, task *domain.Task, outputDir string, onProgress func(downloader.ProgressUpdate)) error {
	driveID, isDir := ExtractDriveID(task.URL)
	if driveID == "" {
		return fmt.Errorf("no Google Drive ID in URL: %s", task.URL)
	}

	configPath := filepath.Join(e.Config.ConfigDir, "rclone.conf")
	remoteName, _, _ := strings.Cut(e.Config.Dest(), ":")

	driveName := utils.SafeFileName(LookupName(driveID, isDir, task.URL))
	task.Mu.Lock()
	custom := task.FileName != "" && task.FileName != "download" && utils.GetFileNameFromURL(task.URL) != task.FileName
	if !custom {
		task.FileName = driveName
	}
	name := task.FileName
	task.Mu.Unlock()

	if err := os.MkdirAll(outputDir, 0750); err != nil {
		return &domain.StorageError{Path: outputDir, Err: err}
	}

	dest := filepath.Join(outputDir, name)
	if !isDir && !custom {
		dest = outputDir + "/" // rclone then uses the name the file has on Drive
	}
	args := buildRcloneDownloadArgs(e.Config, remoteName, driveID, dest, configPath, isDir)

	slog.Info("Starting Drive download via rclone", "taskID", task.ID, "args", strings.Join(args, " "))

	read := func(r io.Reader) {
		scanner := bufio.NewScanner(r)
		scanner.Split(utils.ScanLinesWithCR)
		for scanner.Scan() {
			if p := ParseRcloneLine(scanner.Text()); p.HasSize || p.HasProgress || p.HasSpeed || p.HasETA {
				onProgress(downloader.ProgressUpdate{
					Downloaded: p.Downloaded,
					Total:      p.Total,
					Speed:      p.Speed,
					Progress:   p.Progress,
					ETA:        p.ETA,
				})
			}
		}
	}
	if err := utils.RunPiped(exec.CommandContext(ctx, "rclone", args...), func(io.Reader) {}, read); err != nil {
		return fmt.Errorf("rclone download failed: %w", err)
	}

	return nil
}

func buildRcloneDownloadArgs(cfg *config.Config, remoteName, driveID, dest, configPath string, isDir bool) []string {
	args := []string{"backend", "copyid", remoteName + ":", driveID, dest}
	if isDir {
		args = []string{"copy", fmt.Sprintf("%s,root_folder_id=%s:", remoteName, driveID), dest}
	}
	return append(args,
		"--config", configPath,
		// no --progress: it writes to stdout, but the stats are read from stderr
		"--stats", "1s",
		"--stats-one-line",
		"--stats-log-level", "ERROR",
		"--transfers", cfg.RcloneTransfers,
		"--checkers", cfg.RcloneCheckers,
		"--drive-chunk-size", cfg.RcloneDriveChunkSize,
		"--buffer-size", cfg.RcloneBufferSize,
		"--use-mmap",
		"--no-traverse",
		"--drive-pacer-min-sleep", cfg.RclonePacerMinSleep,
		"--drive-pacer-burst", cfg.RclonePacerBurst,
		"--drive-acknowledge-abuse",
		"--log-level", cfg.RcloneLogLevel,
	)
}

// LineProgress is the parsed content of one rclone stats line. Flags tell
// which fields the line actually carried, so callers never zero out state
// on non-matching lines.
type LineProgress struct {
	Downloaded, Total, Speed int64
	Progress                 float64
	ETA                      time.Duration
	HasSize, HasProgress     bool
	HasSpeed, HasETA         bool
}

var (
	driveFolderRegex = regexp.MustCompile(`folders/([a-zA-Z0-9_-]+)`)
	driveFileRegex   = regexp.MustCompile(`(?:d/|id=)([a-zA-Z0-9_-]+)`)
	driveTitleRegex  = regexp.MustCompile(`(?i)<title>(.*?)</title>`)

	rcloneSizeRegex     = regexp.MustCompile(`(\d+(?:\.\d+)?\s*[a-zA-Z]+i?B)\s*/\s*(\d+(?:\.\d+)?\s*[a-zA-Z]+i?B)`)
	rcloneProgressRegex = regexp.MustCompile(`(\d+(?:\.\d+)?)%`)
	rcloneSpeedRegex    = regexp.MustCompile(`(?i)(?:,|\s)(\d+(?:\.\d+)?\s*[a-zA-Z]+i?B/s)`)
	rcloneETARegex      = regexp.MustCompile(`(?i)(?:ETA\s+|,\s+)(\d+[smhd])`)
)

// ParseRcloneLine parses one rclone --stats-one-line stderr line.
func ParseRcloneLine(line string) LineProgress {
	var p LineProgress

	if matches := rcloneSizeRegex.FindStringSubmatch(line); len(matches) >= 3 {
		p.Downloaded = utils.ParseBytesString(matches[1])
		p.Total = utils.ParseBytesString(matches[2])
		p.HasSize = true
	}

	if matches := rcloneProgressRegex.FindStringSubmatch(line); len(matches) >= 2 {
		if pct, err := strconv.ParseFloat(matches[1], 64); err == nil {
			p.Progress = pct
			p.HasProgress = true
		}
	}

	if matches := rcloneSpeedRegex.FindStringSubmatch(line); len(matches) >= 2 {
		p.Speed = utils.ParseBytesString(matches[1])
		p.HasSpeed = true
	}

	if matches := rcloneETARegex.FindStringSubmatch(line); len(matches) >= 2 {
		if d, err := time.ParseDuration(matches[1]); err == nil {
			p.ETA = d
			p.HasETA = true
		}
	}

	return p
}

func ExtractDriveID(urlStr string) (string, bool) {
	if matches := driveFolderRegex.FindStringSubmatch(urlStr); len(matches) >= 2 {
		return matches[1], true
	}

	if matches := driveFileRegex.FindStringSubmatch(urlStr); len(matches) >= 2 {
		return matches[1], false
	}

	return "", false
}

// LookupName reads the name from the public page. rclone cannot tell it: to rclone the ID is a root, which has
// no name.
func LookupName(id string, isFolder bool, urlStr string) string {
	if name := getDriveNameFromURL(ConstructScrapeURL(id, isFolder, urlStr)); name != "" {
		return name
	}
	if isFolder {
		return "Folder_" + id
	}
	return "File_" + id
}

func getDriveNameFromURL(urlStr string) string {
	if strings.Contains(urlStr, "drive.usercontent.google.com") {
		return ""
	}

	client := netguard.Client(5 * time.Second)
	resp, err := client.Get(urlStr)
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return ""
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*100))
	if err != nil {
		return ""
	}

	matches := driveTitleRegex.FindStringSubmatch(string(body))
	if len(matches) < 2 {
		return ""
	}

	title := html.UnescapeString(matches[1])
	if idx := strings.Index(title, " - Google "); idx != -1 {
		title = title[:idx]
	}
	if strings.Contains(title, "Sign-in") || strings.Contains(title, "Masuk") || strings.Contains(title, "Virus scan") {
		return ""
	}

	return strings.TrimSpace(title)
}

func ConstructScrapeURL(id string, isFolder bool, originalURL string) string {
	if id == "" {
		return originalURL
	}

	if isFolder {
		return fmt.Sprintf("https://drive.google.com/drive/folders/%s", id)
	}
	return fmt.Sprintf("https://drive.google.com/file/d/%s/view", id)
}
