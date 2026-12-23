package uploader

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"zee-mirror/internal/config"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/metrics"
	"zee-mirror/internal/organizer"
	"zee-mirror/pkg/utils"
)

type ProgressUpdate struct {
	Error        string
	UploadedSize int64
	TotalSize    int64
	Progress     float64
	Speed        int64
	ETA          time.Duration
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

type FileUploader interface {
	Upload(ctx context.Context, task *domain.Task, onProgress func(ProgressUpdate)) error
}

type RcloneUploader struct {
	cfg *config.Config
}

func NewRcloneUploader(cfg *config.Config) *RcloneUploader {
	return &RcloneUploader{
		cfg: cfg,
	}
}

func (r *RcloneUploader) Upload(ctx context.Context, task *domain.Task, onProgress func(ProgressUpdate)) error {
	startTime := time.Now()

	uploadPath := task.LocalPath
	if uploadPath == "" {
		return &domain.ExternalError{Tool: "rclone", Err: fmt.Errorf("no file to upload")}
	}

	totalSize := task.TotalSize
	if info, err := os.Stat(uploadPath); err == nil {
		if info.IsDir() {
			dirSize, err := utils.CalculateDirSize(uploadPath)
			if err != nil {
				slog.Warn("Could not calculate directory size", "error", err, "path", uploadPath)
				totalSize = info.Size()
			} else {
				totalSize = dirSize
			}
		} else {
			totalSize = info.Size()
		}
	}

	remoteDest := r.cfg.Dest()
	if task.Dest != "" {
		remoteDest = task.Dest
	}
	subFolder := ""
	if r.cfg.SmartAutoOrganization {
		subFolder = organizer.GetTargetFolder(task.FileName)
	}

	dests := []string{path.Join(remoteDest, subFolder)}
	for _, fallback := range r.cfg.RcloneDestFallbacks {
		dests = append(dests, path.Join(fallback, subFolder))
	}
	var lastErr error
	for i, dest := range dests {
		if i > 0 {
			slog.Info("Failing over upload to fallback remote", "taskID", task.ID, "dest", dest)
		}
		lastErr = r.uploadToDest(ctx, task, uploadPath, totalSize, dest, startTime, onProgress)
		if lastErr == nil || task.IsCancelled() || ctx.Err() != nil {
			break
		}
	}
	if lastErr != nil {
		metrics.UploadDuration.WithLabelValues("rclone", "failed").Observe(time.Since(startTime).Seconds())
		return lastErr
	}
	if task.Dest2 != "" {
		dest := task.Dest2
		if isDir(uploadPath) {
			dest = path.Join(dest, task.FileName)
		}
		if err := r.copy(ctx, task.ID, uploadPath, dest, onProgress); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Error("Failed to upload to the second destination", "taskID", task.ID, "dest", task.Dest2, "error", err)
			onProgress(ProgressUpdate{Error: fmt.Sprintf("Upload ke %s gagal: %v", task.Dest2, err)})
		}
	}

	return nil
}

func isDir(localPath string) bool {
	info, err := os.Stat(localPath)
	return err == nil && info.IsDir()
}

func (r *RcloneUploader) uploadToDest(ctx context.Context, task *domain.Task, uploadPath string, totalSize int64, remoteDest string, startTime time.Time, onProgress func(ProgressUpdate)) error {
	remotePath := path.Join(remoteDest, task.FileName)
	task.RemotePath = remotePath

	folder := isDir(uploadPath)
	if folder {
		remoteDest = remotePath
	}
	if err := r.copy(ctx, task.ID, uploadPath, remoteDest, onProgress); err != nil {
		return err
	}
	if task.IsCancelled() {
		return &domain.ExternalError{Tool: "rclone", Err: fmt.Errorf("task cancelled")}
	}

	r.GenerateRcloneLink(ctx, task)

	onProgress(ProgressUpdate{Progress: 100, UploadedSize: totalSize, TotalSize: totalSize})
	metrics.UploadDuration.WithLabelValues("rclone", "success").Observe(time.Since(startTime).Seconds())
	return nil
}

// copy uploads a file into dest, or the content of a folder.
func (r *RcloneUploader) copy(ctx context.Context, taskID, uploadPath, dest string, onProgress func(ProgressUpdate)) error {
	configPath := filepath.Join(r.cfg.ConfigDir, "rclone.conf")
	args := []string{
		"copy",
		uploadPath,
		dest,
		"--config", configPath,
		// no --progress: its \r-overwrite output starves our line parser in Docker (watchdog killed healthy uploads)
		"--stats", "1s",
		"--stats-one-line",
		// ERROR is printed at every --log-level; without stats lines the watchdog kills healthy uploads
		"--stats-log-level", "ERROR",
		"--transfers", r.cfg.RcloneTransfers,
		"--checkers", r.cfg.RcloneCheckers,
		"--drive-chunk-size", r.cfg.RcloneDriveChunkSize,
		"--drive-upload-cutoff", r.cfg.RcloneDriveChunkSize,
		"--buffer-size", r.cfg.RcloneBufferSize,
		"--low-level-retries", "10",
		"--use-mmap",
		"--size-only",
		"--no-traverse",
		"--drive-pacer-min-sleep", r.cfg.RclonePacerMinSleep,
		"--drive-pacer-burst", r.cfg.RclonePacerBurst,
		"--log-level", r.cfg.RcloneLogLevel,
	}

	// A file from the local Bot API is a link made by the bot. Links inside a folder are not followed:
	// an extracted archive could point one at the bot's own files.
	if info, err := os.Lstat(uploadPath); err == nil && info.Mode()&os.ModeSymlink != 0 && !isDir(uploadPath) {
		args = append(args, "--copy-links")
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := execCommand(ctx, "rclone", args...)

	slog.Info("Starting rclone upload", "taskID", taskID, "args", strings.Join(args, " "))

	done := make(chan struct{})
	lastActivity := time.Now()
	var activityMu sync.Mutex

	wrappedOnProgress := func(up ProgressUpdate) {
		activityMu.Lock()
		lastActivity = time.Now()
		activityMu.Unlock()
		onProgress(up)
	}

	onActivity := func() {
		activityMu.Lock()
		lastActivity = time.Now()
		activityMu.Unlock()
	}

	progressTimeout := 3 * time.Minute

	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				activityMu.Lock()
				stuckFor := time.Since(lastActivity)
				activityMu.Unlock()
				if stuckFor > progressTimeout {
					slog.Error("Rclone upload stuck - no progress for too long, cancelling", "taskID", taskID, "stuckFor", stuckFor)
					cancel()
					return
				}
			}
		}
	}()

	parse := func(reader io.Reader) { r.parseRcloneProgress(taskID, reader, wrappedOnProgress, onActivity) }
	err := utils.RunPiped(cmd, parse, parse)
	close(done)
	if err != nil {
		return &domain.ExternalError{Tool: "rclone", Err: fmt.Errorf("rclone failed: %v", err)}
	}
	return nil
}

// GenerateRcloneLink sets the link shown to the user. It never runs "rclone link", which would make the
// file public.
func (r *RcloneUploader) GenerateRcloneLink(ctx context.Context, task *domain.Task) {
	remotePath := task.RemotePath
	if remotePath == "" {
		remotePath = path.Join(r.cfg.Dest(), task.FileName)
	}

	if r.cfg.IndexURL == "" {
		task.RemoteURL = r.CloudLink(ctx, remotePath)
		return
	}
	if !r.generateIDBasedIndexURL(ctx, task, remotePath) {
		r.generatePathBasedIndexURL(task, remotePath)
	}
}

type remoteEntry struct {
	ID    string
	IsDir bool
}

func (r *RcloneUploader) stat(ctx context.Context, remotePath string) (entry remoteEntry, err error) {
	args := []string{"lsjson", "--stat", remotePath, "--config", filepath.Join(r.cfg.ConfigDir, "rclone.conf"), "--no-modtime", "--no-mimetype"}
	for range 3 { // a new file can take a moment to show up
		var out []byte
		if out, err = execCommand(ctx, "rclone", args...).Output(); err == nil {
			err = json.Unmarshal(out, &entry)
			return entry, err
		}
		if !sleepCtx(ctx, time.Second) {
			break
		}
	}
	slog.Warn("Failed to look up the remote file", "path", remotePath, "error", err)
	return entry, err
}

// CloudLink returns the Google Drive page of a file or folder, which only opens for accounts that already
// have access. It is empty for other storage.
func (r *RcloneUploader) CloudLink(ctx context.Context, remotePath string) string {
	remote, _, _ := strings.Cut(remotePath, ":")
	out, err := execCommand(ctx, "rclone", "listremotes", "--long", "--config", filepath.Join(r.cfg.ConfigDir, "rclone.conf")).Output()
	if err != nil {
		slog.Warn("Failed to list rclone remotes", "error", err)
		return ""
	}
	drive := false
	for line := range strings.Lines(string(out)) {
		name, kind, _ := strings.Cut(line, ":")
		drive = drive || name == remote && strings.TrimSpace(kind) == "drive"
	}
	if !drive {
		return ""
	}

	entry, err := r.stat(ctx, remotePath)
	if err != nil || entry.ID == "" {
		return ""
	}
	if entry.IsDir {
		return "https://drive.google.com/drive/folders/" + entry.ID
	}
	return "https://drive.google.com/file/d/" + entry.ID + "/view"
}

func (r *RcloneUploader) generateIDBasedIndexURL(ctx context.Context, task *domain.Task, remotePath string) bool {
	file, err := r.stat(ctx, remotePath)
	if err != nil || file.ID == "" {
		return false
	}
	parentID := "root"
	if parent := path.Dir(remotePath); parent != "." && !strings.HasSuffix(parent, ":") {
		entry, err := r.stat(ctx, parent)
		if err != nil || entry.ID == "" {
			return false
		}
		parentID = entry.ID
	}

	task.RemoteURL = fmt.Sprintf("%s/id/folder/%s/file/%s/%s", strings.TrimRight(r.cfg.IndexURL, "/"), parentID, file.ID, url.PathEscape(task.FileName))
	return true
}

func (r *RcloneUploader) generatePathBasedIndexURL(task *domain.Task, currentRemotePath string) {
	remotePathSlash := strings.ReplaceAll(currentRemotePath, "\\", "/")
	rcloneDestSlash := strings.ReplaceAll(r.cfg.Dest(), "\\", "/")
	rcloneDestSlash = strings.TrimRight(rcloneDestSlash, "/")

	var relPath string
	if strings.HasPrefix(remotePathSlash, rcloneDestSlash) {
		relPath = strings.TrimPrefix(remotePathSlash, rcloneDestSlash)
	} else {
		parts := strings.SplitN(remotePathSlash, ":", 2)
		if len(parts) > 1 {
			relPath = parts[1]
		} else {
			relPath = remotePathSlash
		}
	}

	relPath = strings.TrimLeft(relPath, "/")
	pathParts := strings.Split(relPath, "/")
	for i, part := range pathParts {
		pathParts[i] = url.PathEscape(part)
	}
	encodedPath := strings.Join(pathParts, "/")
	encodedPath = strings.ReplaceAll(encodedPath, "%2F", "/")

	baseURL := strings.TrimRight(r.cfg.IndexURL, "/")
	task.RemoteURL = fmt.Sprintf("%s/%s", baseURL, encodedPath)
}

// Compiled once: parseRcloneProgress runs these on every output line.
var (
	segmentRegex        = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*([a-zA-Z]*i?[Bb]?)\s*/\s*(\d+(?:\.\d+)?)\s*([a-zA-Z]*i?[Bb]?),\s*(\d+(?:\.\d+)?)%,\s*(\d+(?:\.\d+)?)\s*([a-zA-Z]*i?[Bb]?)/s,\s*ETA\s+([^\d]*)(\d+[smhd](?:\d+[smhd])*)?`)
	simpleProgressRegex = regexp.MustCompile(`(\d+(?:\.\d+)?)%`)
	simpleSizeRegex     = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*([a-zA-Z]*i?[Bb]?)\s*/\s*(\d+(?:\.\d+)?)\s*([a-zA-Z]*i?[Bb]?)`)
	simpleSpeedRegex    = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*([a-zA-Z]*i?[Bb]?)/s`)
)

func (r *RcloneUploader) parseRcloneProgress(taskID string, reader io.Reader, onProgress func(ProgressUpdate), onActivity func()) {
	scanner := bufio.NewScanner(reader)
	scanner.Split(utils.ScanLinesWithCR)

	lineCount := 0
	lastUpdate := time.Now()

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}

		onActivity()

		lineCount++
		if lineCount <= 20 {
			slog.Info("Rclone raw output", "taskID", taskID, "line", line)
		}

		lowerLine := strings.ToLower(line)
		if strings.Contains(lowerLine, "token expired") ||
			strings.Contains(lowerLine, "invalid_grant") ||
			strings.Contains(lowerLine, "unauthorized") ||
			strings.Contains(lowerLine, "token_has_expired") ||
			strings.Contains(lowerLine, "oauth2") && strings.Contains(lowerLine, "error") {
			slog.Error("Rclone auth error detected", "taskID", taskID, "line", line)
			onProgress(ProgressUpdate{Error: "Rclone token expired! Refresh token dengan: docker exec -it zee-mirror-bot rclone config"})
		}

		allMatches := segmentRegex.FindAllStringSubmatch(line, -1)

		if len(allMatches) > 0 {
			for i, matches := range allMatches {
				if len(matches) >= 8 {
					uploadedVal := matches[1] + matches[2]
					totalVal := matches[3] + matches[4]

					upd := ProgressUpdate{
						UploadedSize: utils.ParseBytesString(uploadedVal),
						TotalSize:    utils.ParseBytesString(totalVal),
						Speed:        utils.ParseBytesString(matches[6] + matches[7]),
					}

					if pct, err := strconv.ParseFloat(matches[5], 64); err == nil {
						upd.Progress = pct
					}

					if len(matches) >= 10 && matches[9] != "" {
						if d, err := time.ParseDuration(matches[9]); err == nil {
							upd.ETA = d
						}
					}

					if i%10 == 0 && time.Since(lastUpdate) >= 2*time.Second {
						onProgress(upd)
						lastUpdate = time.Now()
					}
				}
			}
		} else {
			upd := ProgressUpdate{}
			found := false

			if allPct := simpleProgressRegex.FindAllStringSubmatch(line, -1); len(allPct) > 0 {
				lastPct := allPct[len(allPct)-1]
				if pct, err := strconv.ParseFloat(lastPct[1], 64); err == nil {
					upd.Progress = pct
					found = true
				}
			}

			if allSize := simpleSizeRegex.FindAllStringSubmatch(line, -1); len(allSize) > 0 {
				lastSize := allSize[len(allSize)-1]
				if len(lastSize) >= 5 {
					upd.UploadedSize = utils.ParseBytesString(lastSize[1] + lastSize[2])
					upd.TotalSize = utils.ParseBytesString(lastSize[3] + lastSize[4])
					found = true
				}
			}

			if allSpeed := simpleSpeedRegex.FindAllStringSubmatch(line, -1); len(allSpeed) > 0 {
				lastSpeed := allSpeed[len(allSpeed)-1]
				if len(lastSpeed) >= 3 {
					upd.Speed = utils.ParseBytesString(lastSpeed[1] + lastSpeed[2])
					found = true
				}
			}

			if found && time.Since(lastUpdate) >= 2*time.Second {
				onProgress(upd)
				lastUpdate = time.Now()
			}
		}
	}
}
