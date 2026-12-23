package media

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"zee-mirror/internal/service"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func GetErrorMessage(title, content string) string {
	return fmt.Sprintf("❌ *%s*\n\n%s", title, content)
}

func GetSuccessMessage(title, content string) string {
	return fmt.Sprintf("✅ *%s*\n\n%s", title, content)
}

// begin saves the replied file and shows a status message. If it returns false, the user already has the reason.
func begin(s *service.BotService, message *tgbotapi.Message, usage, status string) (inputPath string, sent tgbotapi.Message, ok bool) {
	if !s.IsAuthorized(message.From.ID) {
		return "", sent, false
	}
	if err := s.CheckQuota(message.From.ID); err != nil {
		s.Reply(message, GetErrorMessage("QUOTA EXCEEDED", utils.EscapeMarkdownV2(err.Error())))
		return "", sent, false
	}

	fileID, fileName := s.GetFileFromMessage(message)
	if fileID == "" {
		s.Reply(message, "⚠️ *Format Salah*\n\n"+usage)
		return "", sent, false
	}

	statusMsg := tgbotapi.NewMessage(message.Chat.ID, status)
	statusMsg.ParseMode = tgbotapi.ModeMarkdownV2
	sent, err := s.Send(statusMsg)
	if err != nil {
		slog.Error("Failed to send status message", "error", err)
		s.Reply(message, "❌ *Gagal mengirim pesan status*")
		return "", sent, false
	}

	inputPath, err = s.DownloadTelegramFile(fileID, fileName)
	if err != nil {
		downloadFailed(s, sent, err)
		return "", sent, false
	}
	return inputPath, sent, true
}

func downloadFailed(s *service.BotService, sent tgbotapi.Message, err error) {
	slog.Error("Failed to download media file", "error", err)
	s.EditMessage(sent.Chat.ID, sent.MessageID, "❌ *Gagal download file*\nError: "+utils.EscapeMarkdownV2(utils.RedactToken(err.Error())))
}

// ffmpeg runs one conversion and tells the user if it fails.
func ffmpeg(s *service.BotService, sent tgbotapi.Message, timeout time.Duration, action string, args ...string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	output, err := execCommand(ctx, "ffmpeg", append(args, "-y")...).CombinedOutput()
	if err != nil {
		s.EditMessage(sent.Chat.ID, sent.MessageID, fmt.Sprintf("❌ *Gagal %s*\n\nError: %s\n\nOutput \\(tail\\):\n`%s`",
			action,
			utils.EscapeMarkdownV2(err.Error()),
			utils.EscapeMarkdownV2Code(utils.GetLastLines(string(output), 15))))
		return false
	}
	return true
}

func offerUpload(s *service.BotService, sent tgbotapi.Message, title, outputPath, details string) {
	content := fmt.Sprintf("🎬 Output: `%s`\\!\n%s\nKlik tombol di bawah untuk upload ke Drive\\.",
		utils.EscapeMarkdownV2Code(filepath.Base(outputPath)), details)
	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("📤 Upload ke Drive", "media_m:"+s.StorePath(outputPath)),
		),
	)
	s.EditMessageWithMarkup(sent.Chat.ID, sent.MessageID, GetSuccessMessage(title, content), &keyboard)
}

// withSuffix returns the path of a result next to its input.
func withSuffix(inputPath, suffix string) string {
	return strings.TrimSuffix(inputPath, filepath.Ext(inputPath)) + suffix
}

func firstArg(args, fallback string) string {
	if parts := strings.Fields(args); len(parts) > 0 {
		return parts[0]
	}
	return fallback
}

func HandleExtractAudio(s *service.BotService, message *tgbotapi.Message, _ string) {
	inputPath, sent, ok := begin(s, message, "Reply ke file video dengan `/extractaudio`", "🎵 *Extracting audio\\.\\.\\.*")
	if !ok {
		return
	}

	if hasAudio, err := s.HasAudioStream(inputPath); err != nil || !hasAudio {
		s.EditMessage(sent.Chat.ID, sent.MessageID, GetErrorMessage("NO AUDIO", "Video ini tidak memiliki track audio untuk di\\-extract\\."))
		return
	}

	outputPath := withSuffix(inputPath, "_audio.mp3")
	if ffmpeg(s, sent, 30*time.Minute, "extract audio", "-i", inputPath, "-vn", "-acodec", "libmp3lame", "-q:a", "2", outputPath) {
		offerUpload(s, sent, "AUDIO EXTRACTED", outputPath, "")
	}
}

func HandleCompressVideo(s *service.BotService, message *tgbotapi.Message, args string) {
	inputPath, sent, ok := begin(s, message, "Reply ke file video dengan `/compress [quality]`\n\nQuality: low, medium, high \\(default: medium\\)", "🗜️ *Compressing video\\.\\.\\.*")
	if !ok {
		return
	}

	quality := firstArg(args, "medium")
	crf := "28"
	switch quality {
	case "low":
		crf = "32"
	case "high":
		crf = "23"
	}

	outputPath := withSuffix(inputPath, "_compressed"+filepath.Ext(inputPath))
	if ffmpeg(s, sent, 2*time.Hour, "compress video", "-i", inputPath,
		"-c:v", "libx264", "-crf", crf, "-preset", "medium",
		"-c:a", "aac", "-b:a", "128k",
		outputPath) {
		offerUpload(s, sent, "VIDEO COMPRESSED", outputPath, "📊 Quality: "+utils.EscapeMarkdownV2(quality)+"\n")
	}
}

func HandleGenerateThumbnail(s *service.BotService, message *tgbotapi.Message, args string) {
	inputPath, sent, ok := begin(s, message, "Reply ke file video dengan `/thumbnail [timestamp]`\n\nContoh: `/thumbnail 00:01:30`", "🖼️ *Generating thumbnail\\.\\.\\.*")
	if !ok {
		return
	}
	defer func() { _ = os.RemoveAll(filepath.Dir(inputPath)) }()

	timestamp := firstArg(args, "00:00:05")
	outputPath := withSuffix(inputPath, "_thumb.jpg")
	if !ffmpeg(s, sent, 2*time.Minute, "generate thumbnail", "-i", inputPath, "-ss", timestamp, "-vframes", "1", "-q:v", "2", outputPath) {
		return
	}

	photo := tgbotapi.NewPhoto(message.Chat.ID, tgbotapi.FilePath(outputPath))
	photo.Caption = fmt.Sprintf("🖼️ Thumbnail from `%s` at %s", utils.EscapeMarkdownV2Code(filepath.Base(inputPath)), utils.EscapeMarkdownV2(timestamp))
	photo.ParseMode = tgbotapi.ModeMarkdownV2
	_, _ = s.Send(photo)

	_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(sent.Chat.ID, sent.MessageID))
}

// beginWithSubtitle is begin for commands that also need a subtitle. A message can only reply to one
// file, so the subtitle is the message itself and the command is its caption.
func beginWithSubtitle(s *service.BotService, message *tgbotapi.Message, command, status string) (videoPath, subPath string, sent tgbotapi.Message, ok bool) {
	usage := "Reply ke video dengan mengirim file subtitle \\(srt, ass, ssa, vtt\\), lalu isi caption\\-nya dengan `/" + command + "`"
	ext := ""
	if message.Document != nil {
		ext = strings.ToLower(filepath.Ext(message.Document.FileName))
	}
	if !slices.Contains([]string{".srt", ".ass", ".ssa", ".vtt"}, ext) {
		s.Reply(message, "⚠️ *Format Salah*\n\n"+usage)
		return "", "", sent, false
	}

	videoPath, sent, ok = begin(s, message, usage, status)
	if !ok {
		return "", "", sent, false
	}
	// A fixed name, because it becomes part of an ffmpeg filter.
	subPath, err := s.DownloadTelegramFile(message.Document.FileID, "subtitle"+ext)
	if err != nil {
		downloadFailed(s, sent, err)
		return "", "", sent, false
	}
	return videoPath, subPath, sent, true
}

func HandleEmbedSubtitle(s *service.BotService, message *tgbotapi.Message, _ string) {
	videoPath, subPath, sent, ok := beginWithSubtitle(s, message, "subtitle", "📝 *Embedding subtitle\\.\\.\\.*")
	if !ok {
		return
	}

	ext := filepath.Ext(videoPath)
	codec := "mov_text"
	switch strings.ToLower(ext) {
	case ".mkv":
		codec = "srt"
	case ".webm":
		codec = "webvtt"
	}

	outputPath := withSuffix(videoPath, "_subbed"+ext)
	if ffmpeg(s, sent, 30*time.Minute, "embed subtitle", "-i", videoPath, "-i", subPath, "-c", "copy", "-c:s", codec, outputPath) {
		offerUpload(s, sent, "SUBTITLE EMBEDDED", outputPath, "")
	}
}

func HandleConvertFormat(s *service.BotService, message *tgbotapi.Message, args string) {
	const usage = "Reply ke file dengan `/convert mkv`\n\nSupported: mp4, mkv, avi, mov, webm, mp3, aac, flac, wav"
	targetFormat := strings.ToLower(firstArg(args, ""))
	codecs := []string{"-c:v", "copy", "-c:a", "copy"}
	switch targetFormat {
	case "mp4", "mkv", "avi", "mov", "webm":
	case "mp3", "aac", "flac", "wav":
		codecs = []string{"-vn"}
	default:
		s.Reply(message, "❌ *Format tidak didukung*\n\n"+usage)
		return
	}

	inputPath, sent, ok := begin(s, message, usage, fmt.Sprintf("🔄 *Converting to %s\\.\\.\\.*", targetFormat))
	if !ok {
		return
	}

	outputPath := withSuffix(inputPath, "_converted."+targetFormat)
	if ffmpeg(s, sent, 2*time.Hour, "convert format", append(append([]string{"-i", inputPath}, codecs...), outputPath)...) {
		offerUpload(s, sent, "MEDIA CONVERTED", outputPath, "")
	}
}

func HandleMediaInfo(s *service.BotService, message *tgbotapi.Message, _ string) {
	inputPath, sent, ok := begin(s, message, "Reply ke file media dengan `/mediainfo`", "🔎 *Membaca info media\\.\\.\\.*")
	if !ok {
		return
	}
	defer func() { _ = os.RemoveAll(filepath.Dir(inputPath)) }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := execCommand(ctx, "ffprobe", "-v", "quiet", "-print_format", "json", "-show_format", "-show_streams", inputPath)
	output, err := cmd.Output()
	if err != nil {
		s.EditMessage(sent.Chat.ID, sent.MessageID, fmt.Sprintf("❌ *Gagal mendapatkan info*\n\nError: %s", utils.EscapeMarkdownV2(err.Error())))
		return
	}

	var probe service.FFProbeOutput
	if err := json.Unmarshal(output, &probe); err != nil {
		slog.Error("FFProbe JSON unmarshal failed", "error", err)
		s.EditMessage(sent.Chat.ID, sent.MessageID, "❌ *Gagal menguraikan metadata file*")
		return
	}

	s.EditMessage(sent.Chat.ID, sent.MessageID, s.FormatMediaInfo(filepath.Base(inputPath), probe))
}

func HandleMediaMirrorCallback(s *service.BotService, cb *tgbotapi.CallbackQuery, parts []string) {
	if len(parts) < 2 {
		return
	}

	pathID := parts[1]
	fullPath, ok := s.GetPath(pathID)
	if !ok {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(cb.ID, "❌ Link kadaluarsa atau tidak valid!"))
		return
	}

	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(cb.ID, "❌ File sudah dihapus dari server!"))
		return
	}

	_, _ = s.Bot.Request(tgbotapi.NewCallback(cb.ID, "📤 Memulai mirror ke Drive..."))

	s.TaskManager.Mu.Lock()
	s.TaskManager.LastStatusMsg[cb.Message.Chat.ID] = cb.Message.MessageID
	s.TaskManager.Mu.Unlock()

	url := "file://" + fullPath
	fileName := filepath.Base(fullPath)

	replyID := 0
	if cb.Message.ReplyToMessage != nil {
		replyID = cb.Message.ReplyToMessage.MessageID
	}

	task, err := s.TaskManager.CreateTask(service.NewTask{
		Type: service.TypeMirror, URL: url, FileName: fileName,
		ChatID: cb.Message.Chat.ID, ReplyID: replyID, UserID: cb.From.ID,
	})
	if err != nil {
		s.HandleCreateTaskError(cb.Message.Chat.ID, cb.Message.MessageID, err)
		return
	}
	s.HandleAutoDelete(task)
	s.UpdateSharedDashboard(cb.Message.Chat.ID, false)
	slog.Info("Local media mirror task created", "taskID", task.ID, "path", fullPath)
}

func HandleScreenshots(s *service.BotService, message *tgbotapi.Message, args string) {
	count := 4
	_, _ = fmt.Sscanf(args, "%d", &count)
	count = max(1, min(count, 10))

	inputPath, sent, ok := begin(s, message, "Reply ke video dengan `/screenshots [count]`", fmt.Sprintf("📸 *Generating %d screenshots\\.\\.\\.*", count))
	if !ok {
		return
	}
	defer func() { _ = os.RemoveAll(filepath.Dir(inputPath)) }()

	screenshots, err := s.GenerateScreenshotsList(inputPath, count)
	if err != nil {
		s.EditMessage(sent.Chat.ID, sent.MessageID, fmt.Sprintf("❌ *Gagal generate screenshots*\n\nError: %s", utils.EscapeMarkdownV2(err.Error())))
		return
	}

	var mediaGroup []interface{}
	for _, ss := range screenshots {
		photo := tgbotapi.NewInputMediaPhoto(tgbotapi.FilePath(ss))
		mediaGroup = append(mediaGroup, photo)
	}

	mediaMsg := tgbotapi.NewMediaGroup(message.Chat.ID, mediaGroup)
	_, _ = s.Send(mediaMsg)

	_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(sent.Chat.ID, sent.MessageID))
}

func HandleHardsub(s *service.BotService, message *tgbotapi.Message, _ string) {
	videoPath, subPath, sent, ok := beginWithSubtitle(s, message, "hardsub", "🔥 *Burning subtitle \\(Hard\\-sub\\)\\.\\.\\.*\n_Proses ini memakan waktu lebih lama karena harus re\\-encoding\\._")
	if !ok {
		return
	}

	filterPath := strings.ReplaceAll(filepath.ToSlash(subPath), ":", "\\:")
	outputPath := withSuffix(videoPath, "_hardsub"+filepath.Ext(videoPath))
	if ffmpeg(s, sent, 2*time.Hour, "burn subtitle", "-i", videoPath,
		"-vf", fmt.Sprintf("subtitles='%s'", filterPath),
		"-c:v", "libx264", "-crf", "23", "-preset", "medium",
		"-c:a", "copy",
		outputPath) {
		offerUpload(s, sent, "SUBTITLE BURNED", outputPath, "")
	}
}

var sizeRe = regexp.MustCompile(`^\d{2,5}[x:]\d{2,5}$`)

// scaleFor turns a preset or a WxH size into ffmpeg's W:H, or "" if it is neither.
func scaleFor(resolution string) string {
	switch resolution = strings.ToLower(resolution); resolution {
	case "4k":
		return "3840:2160"
	case "2k":
		return "2560:1440"
	case "1080p":
		return "1920:1080"
	case "720p":
		return "1280:720"
	case "480p":
		return "854:480"
	case "360p":
		return "640:360"
	}
	if !sizeRe.MatchString(resolution) {
		return ""
	}
	return strings.Replace(resolution, "x", ":", 1)
}

func HandleRescale(s *service.BotService, message *tgbotapi.Message, args string) {
	const usage = "Reply ke video dengan `/rescale 1280x720` atau `/rescale 720p`"
	resolution := firstArg(args, "")
	scale := scaleFor(resolution)
	if scale == "" {
		s.Reply(message, "❌ *Resolusi tidak valid*\n\n"+usage)
		return
	}

	inputPath, sent, ok := begin(s, message, usage, fmt.Sprintf("📐 *Rescaling video to %s\\.\\.\\.*", resolution))
	if !ok {
		return
	}

	outputPath := withSuffix(inputPath, "_"+strings.ReplaceAll(scale, ":", "x")+filepath.Ext(inputPath))
	if ffmpeg(s, sent, 2*time.Hour, "rescale video", "-i", inputPath,
		"-vf", fmt.Sprintf("scale=%s:force_original_aspect_ratio=decrease,pad=%s:(ow-iw)/2:(oh-ih)/2", scale, scale),
		"-c:v", "libx264", "-crf", "23", "-preset", "medium",
		"-c:a", "copy",
		outputPath) {
		offerUpload(s, sent, "VIDEO RESCALED", outputPath, "📐 Resolution: "+utils.EscapeMarkdownV2(resolution)+"\n")
	}
}
