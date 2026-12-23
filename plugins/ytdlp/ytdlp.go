package ytdlp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
	"zee-mirror/internal/config"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/downloader"
	"zee-mirror/internal/parser"
	"zee-mirror/pkg/netguard"
	"zee-mirror/pkg/utils"
	"zee-mirror/plugins/registry"
)

func init() {
	registry.RegisterMediaDownloader("ytdlp", func(cfg *config.Config) downloader.MediaDownloader {
		return NewEngine(cfg.ConfigDir)
	})
}

type Engine struct {
	ConfigDir string
}

type VideoFormat struct {
	Height int
	FPS    float64
}

func NewEngine(configDir string) *Engine {
	return &Engine{
		ConfigDir: configDir,
	}
}

func (e *Engine) GetFormats(ctx context.Context, url string) (map[int]downloader.FormatInfo, error) {
	args := []string{
		"-j",
		"--no-playlist",
		"--extractor-args", "youtube:player-client=web_creator,android_vr,ios,android",
		"--socket-timeout", "60",
		"--add-header", "Accept-Language: en-US,en;q=0.9",
		"--js-runtime", "node",
		"--playlist-items", "0",
	}

	cookiesPath := filepath.Join(e.ConfigDir, "cookies.txt")
	if _, err := os.Stat(cookiesPath); err == nil {
		args = append(args, "--cookies", cookiesPath)
	}

	args = append(args, "--", url)
	output, err := e.runYTDLP(ctx, args...)
	if err != nil {
		slog.Warn("YTDLP analysis first attempt failed, retrying with fallback clients...", "error", err)
		for i, arg := range args {
			if arg == "youtube:player-client=web_creator,android_vr,ios,android" {
				args[i] = "youtube:player-client=web_creator,android_vr"
				break
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
		output, err = e.runYTDLP(ctx, args...)
		if err != nil {
			return nil, err
		}
	}

	var data struct {
		Formats []struct {
			FormatID       string  `json:"format_id"`
			VCodec         string  `json:"vcodec"`
			ACodec         string  `json:"acodec"`
			FPS            float64 `json:"fps"`
			Height         int     `json:"height"`
			Filesize       int64   `json:"filesize"`
			FilesizeApprox int64   `json:"filesize_approx"`
		} `json:"formats"`
	}

	if err := json.Unmarshal(output, &data); err != nil {
		return nil, err
	}

	var bestAudioSize int64
	var bestVideoSize int64
	for _, f := range data.Formats {
		size := f.Filesize
		if size == 0 {
			size = f.FilesizeApprox
		}
		if f.VCodec == "none" && f.ACodec != "none" {
			if size > bestAudioSize {
				bestAudioSize = size
			}
		}
	}

	resMap := make(map[int]downloader.FormatInfo)
	for _, f := range data.Formats {
		if strings.HasPrefix(f.FormatID, "sb") {
			continue
		}

		size := f.Filesize
		if size == 0 {
			size = f.FilesizeApprox
		}

		if f.Height > 0 && f.VCodec != "" && f.VCodec != "none" {
			totalSize := size
			if f.ACodec == "none" {
				if size > 0 && bestAudioSize > 0 {
					totalSize = size + bestAudioSize
				} else {
					totalSize = 0
				}
			}
			if totalSize > bestVideoSize {
				bestVideoSize = totalSize
			}

			existing, ok := resMap[f.Height]
			if !ok || f.FPS > existing.FPS || (f.FPS == existing.FPS && totalSize > existing.Size) {
				resMap[f.Height] = downloader.FormatInfo{
					FPS:  f.FPS,
					Size: totalSize,
				}
			}
		}
	}

	if bestAudioSize > 0 {
		resMap[0] = downloader.FormatInfo{Size: bestAudioSize}
	}
	if bestVideoSize > 0 {
		resMap[-1] = downloader.FormatInfo{Size: bestVideoSize}
	}

	return resMap, nil
}

func (e *Engine) GetPlaylistMetadata(ctx context.Context, url string) (*downloader.PlaylistMetadata, error) {
	args := []string{
		"--flat-playlist",
		"-J",
		"--extractor-args", "youtube:player-client=web_creator,android_vr,ios,android",
		"--socket-timeout", "60",
		"--js-runtime", "node",
	}

	cookiesPath := filepath.Join(e.ConfigDir, "cookies.txt")
	if _, err := os.Stat(cookiesPath); err == nil {
		args = append(args, "--cookies", cookiesPath)
	}
	args = append(args, "--", url)

	output, err := e.runYTDLP(ctx, args...)
	if err != nil {
		slog.Warn("YTDLP playlist first attempt failed, retrying...", "error", err, "url", url)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
		output, err = e.runYTDLP(ctx, args...)
		if err != nil {
			return nil, err
		}
	}

	var metadata downloader.PlaylistMetadata
	if err := json.Unmarshal(output, &metadata); err != nil {
		var singleEntry downloader.PlaylistEntry
		if errJSON := json.Unmarshal(output, &singleEntry); errJSON == nil && singleEntry.ID != "" {
			return &downloader.PlaylistMetadata{
				Title:   singleEntry.Title,
				Entries: []downloader.PlaylistEntry{singleEntry},
			}, nil
		}
		return nil, err
	}

	return &metadata, nil
}

func (e *Engine) IsPlaylist(url string) bool {
	lower := strings.ToLower(url)
	return strings.Contains(lower, "playlist") || strings.Contains(lower, "list=") || strings.Contains(lower, "/channel/") || strings.Contains(lower, "/user/") || strings.Contains(lower, "/c/") || strings.Contains(lower, "@")
}

func (e *Engine) Download(ctx context.Context, task *domain.Task, outputDir string, onProgress func(downloader.ProgressUpdate)) error {
	if errDir := os.MkdirAll(outputDir, 0750); errDir != nil {
		return &domain.StorageError{Path: outputDir, Err: errDir}
	}

	args := e.buildYTDLPArgs(task, outputDir)
	cmd := execCommand(ctx, "yt-dlp", append([]string{"--proxy", netguard.ProxyURL()}, args...)...)

	var warnings, failures []string
	err := utils.RunPiped(cmd, func(r io.Reader) { e.parseProgress(r, onProgress) }, func(r io.Reader) {
		scanner := bufio.NewScanner(r)
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case strings.Contains(line, "ERROR:"):
				failures = append(failures, line)
				onProgress(downloader.ProgressUpdate{Error: line})
			case strings.Contains(line, "WARNING:"):
				warnings = append(warnings, line)
			}
		}
	})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if len(failures) == 0 {
			failures = warnings
		}
		if len(failures) > 0 {
			err = fmt.Errorf("%s", strings.Join(failures, "\n"))
		}
		return &domain.ExternalError{Tool: "yt-dlp", Err: err}
	}

	if task.Hardsub && task.SubtitleLangs != "" {
		onProgress(downloader.ProgressUpdate{Message: "Burning subtitles..."})
		if err := e.burnSubtitles(ctx, outputDir, task.SubtitleLangs); err != nil {
			slog.Error("Failed to burn subtitles", "error", err)

			onProgress(downloader.ProgressUpdate{Error: "Hardsub failed: " + err.Error()})
		} else {
			onProgress(downloader.ProgressUpdate{Message: "Hardsubbing completed!"})
		}
	}

	return nil
}

// burnSubtitles draws one subtitle into the picture: the first of langs that was downloaded.
func (e *Engine) burnSubtitles(ctx context.Context, dir, langs string) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	var videoFile string
	var subFiles []string
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		path := filepath.Join(dir, f.Name())
		switch strings.ToLower(filepath.Ext(f.Name())) {
		case ".mp4", ".mkv", ".webm":
			videoFile = path
		case ".srt", ".vtt", ".ass":
			subFiles = append(subFiles, path)
		}
	}
	if videoFile == "" || len(subFiles) == 0 {
		return fmt.Errorf("video or subtitle file not found for burning")
	}

	chosen := subFiles[0]
pick:
	for lang := range strings.SplitSeq(langs, ",") {
		for _, sub := range subFiles {
			if strings.HasSuffix(strings.TrimSuffix(sub, filepath.Ext(sub)), "."+strings.TrimSpace(lang)) {
				chosen = sub
				break pick
			}
		}
	}

	// A plain name: quotes and other signs in the title would break the ffmpeg filter.
	subFile := filepath.Join(dir, "sub"+strings.ToLower(filepath.Ext(chosen)))
	if err := os.Rename(chosen, subFile); err != nil {
		return err
	}
	outputFile := filepath.Join(dir, "hardsub.tmp.mp4")
	filterPath := strings.ReplaceAll(filepath.ToSlash(subFile), ":", "\\:")

	cmd := execCommand(ctx, "ffmpeg",
		"-i", videoFile,
		"-vf", fmt.Sprintf("subtitles='%s'", filterPath),
		"-c:a", "aac", // the audio of a webm file does not belong in an mp4
		"-y",
		outputFile,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(outputFile)
		return fmt.Errorf("ffmpeg failed: %v, output: %s", err, string(out))
	}

	for _, f := range append(subFiles, subFile, videoFile) {
		_ = os.Remove(f)
	}
	return os.Rename(outputFile, strings.TrimSuffix(videoFile, filepath.Ext(videoFile))+".mp4")
}

func (e *Engine) buildYTDLPArgs(task *domain.Task, outputDir string) []string {
	outputTemplate := "%(title)s.%(ext)s"
	if task.FileName != "" && task.FileName != "video" && task.FileName != "unknown_file" && task.FileName != "watch" {
		// yt-dlp reads "%" as the start of a field.
		name := strings.ReplaceAll(task.FileName, "%", "%%")
		ext := filepath.Ext(name)
		if ext != "" {
			lowerExt := strings.ToLower(ext)
			switch {
			case lowerExt == ".m3u8":
				outputTemplate = strings.TrimSuffix(name, ext) + ".mp4"
			case task.Quality == "audio" && (lowerExt == ".webm" || lowerExt == ".mp4" || lowerExt == ".mkv"):
				outputTemplate = strings.TrimSuffix(name, ext) + ".%(ext)s"
			default:
				outputTemplate = name
			}
		} else {
			outputTemplate = name + ".%(ext)s"
		}
	}

	args := []string{
		"-o", filepath.Join(outputDir, outputTemplate),
		"--newline", "--no-playlist",
		"--continue",
		"--ignore-errors",
		"--extractor-args", "youtube:player-client=web_creator,android_vr,ios,android",
		"--socket-timeout", "120",
		"--concurrent-fragments", "16",
		"--buffer-size", "1M",
		"--add-header", "Accept-Language: en-US,en;q=0.9",
		"--js-runtime", "node",
		"--no-cache-dir",
	}

	if task.Quality != "audio" {
		args = append(args, "--merge-output-format", "mp4")
		args = append(args, "--format-sort", "res,fps,codec:vp9,vcodec,br")
	}

	if task.SubtitleLangs != "" {
		args = append(args, "--write-subs", "--write-auto-subs")
		args = append(args, "--sub-langs", task.SubtitleLangs)
		if !task.Hardsub {
			args = append(args, "--embed-subs")
		}
	}

	cookiesPath := filepath.Join(e.ConfigDir, "cookies.txt")
	if _, err := os.Stat(cookiesPath); err == nil {
		args = append(args, "--cookies", cookiesPath)
	}

	if task.Quality != "" {
		if task.Quality == "audio" {
			args = append(args, "-f", "bestaudio/best")
			args = append(args, "-x", "--audio-format", "mp3", "--audio-quality", "4")
		} else {
			format := fmt.Sprintf("bestvideo[height<=?%[1]s]+bestaudio/best[height<=?%[1]s]/best[height<=?%[1]s]", strings.TrimSuffix(task.Quality, "p"))
			args = append(args, "-f", format)
		}
	}

	args = append(args, "--", task.URL)
	return args
}

func (e *Engine) parseProgress(reader io.Reader, onProgress func(downloader.ProgressUpdate)) {
	scanner := bufio.NewScanner(reader)
	scanner.Split(utils.ScanLinesWithCR)
	for scanner.Scan() {
		line := scanner.Text()
		update := downloader.ProgressUpdate{}

		if strings.Contains(line, "ERROR:") {
			update.Error = line
		}

		switch {
		case strings.HasPrefix(line, "[download] Destination:"):
			title := strings.TrimPrefix(line, "[download] Destination:")
			update.FileName = filepath.Base(strings.TrimSpace(title))
		case strings.HasPrefix(line, "[download]") && strings.Contains(line, "has already been downloaded"):
			title := strings.TrimPrefix(line, "[download]")
			title = strings.TrimSuffix(title, " has already been downloaded")
			update.FileName = filepath.Base(strings.TrimSpace(title))
		case strings.HasPrefix(line, "[ExtractAudio]"):
			update.Message = "Extracting/Converting Audio..."
			if strings.Contains(line, "Destination:") {
				parts := strings.SplitN(line, "Destination:", 2)
				update.FileName = filepath.Base(strings.TrimSpace(parts[1]))
			}
		case strings.HasPrefix(line, "[Merger]"):
			update.Message = "Merging Video/Audio..."
			if strings.Contains(line, "Merging formats into") {
				parts := strings.SplitN(line, "into", 2)
				update.FileName = filepath.Base(strings.TrimSpace(parts[1]))
				update.FileName = strings.Trim(update.FileName, "\"")
			}
		case strings.HasPrefix(line, "[VideoConvertor]"):
			update.Message = "Converting Video Format..."
			if strings.Contains(line, "Destination:") {
				parts := strings.SplitN(line, "Destination:", 2)
				update.FileName = filepath.Base(strings.TrimSpace(parts[1]))
			}
		case strings.HasPrefix(line, "[Metadata]"):
			update.Message = "Adding Metadata..."
		}

		p := parser.ParseYTDLPLine(line)
		if p.Found {
			update.Progress = p.Progress
			update.Total = p.Total
			update.Downloaded = p.Downloaded
			update.Speed = p.Speed
			update.ETA = p.ETA
			update.Connections = 16
		}

		if update.FileName != "" || update.Progress != 0 || update.Error != "" || update.Message != "" {
			slog.Debug("YTDLP parsed progress", "msg", update.Message, "file", update.FileName, "progress", update.Progress)
			onProgress(update)
		}
	}
}
func (e *Engine) runYTDLP(ctx context.Context, args ...string) ([]byte, error) {
	cmd := execCommand(ctx, "yt-dlp", append([]string{"--proxy", netguard.ProxyURL()}, args...)...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		stderrStr := stderr.String()
		if stderrStr != "" {
			return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderrStr))
		}
		return nil, err
	}
	return []byte(stdout.String()), nil
}
