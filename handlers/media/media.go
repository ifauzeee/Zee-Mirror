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
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

// begin saves the replied file and shows a status message. If it returns false, the user already has the reason.
func begin(s *service.BotService, message *tgbotapi.Message, usage, status string) (inputPath string, sent tgbotapi.Message, ok bool) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAuthorized(message.From.ID) {
		return "", sent, false
	}
	if err := s.CheckQuota(message.From.ID); err != nil {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "BATAS HARIAN HABIS", "QUOTA EXCEEDED"), utils.EscapeMarkdownV2(i18n.Error(lang, err.Error()))))
		return "", sent, false
	}

	var fileID, fileName string
	if message.ReplyToMessage != nil {
		fileID, fileName, _ = s.ExtractFileFromReply(message.ReplyToMessage)
	}
	if fileID == "" {
		s.Reply(message, i18n.Pick(lang, "⚠️ *Format Salah*\n\n", "⚠️ *Wrong Format*\n\n")+usage)
		return "", sent, false
	}

	statusMsg := tgbotapi.NewMessage(message.Chat.ID, status)
	statusMsg.ParseMode = tgbotapi.ModeMarkdownV2
	sent, err := s.Send(statusMsg)
	if err != nil {
		slog.Error("Failed to send status message", "error", err)
		s.Reply(message, i18n.Pick(lang, "❌ *Gagal mengirim pesan status*", "❌ *Could not send the status message*"))
		return "", sent, false
	}

	inputPath, err = s.DownloadTelegramFile(fileID, fileName)
	if err != nil {
		downloadFailed(s, lang, sent, err)
		return "", sent, false
	}
	return inputPath, sent, true
}

func downloadFailed(s *service.BotService, lang string, sent tgbotapi.Message, err error) {
	slog.Error("Failed to download media file", "error", err)
	s.EditMessage(sent.Chat.ID, sent.MessageID, i18n.Pick(lang, "❌ *Gagal download file*\nError: ", "❌ *Could not download the file*\nError: ")+utils.EscapeMarkdownV2(i18n.Error(lang, utils.RedactToken(err.Error()))))
}

// ffmpeg runs one conversion and tells the user if it fails.
func ffmpeg(s *service.BotService, lang string, sent tgbotapi.Message, timeout time.Duration, action string, args ...string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	output, err := execCommand(ctx, "ffmpeg", append(args, "-y")...).CombinedOutput()
	if err != nil {
		s.EditMessage(sent.Chat.ID, sent.MessageID, fmt.Sprintf(i18n.Pick(lang, "❌ *Gagal %s*\n\nError: %s\n\nOutput terakhir:\n`%s`", "❌ *Could not %s*\n\nError: %s\n\nLast output:\n`%s`"),
			action,
			utils.EscapeMarkdownV2(i18n.Error(lang, err.Error())),
			utils.EscapeMarkdownV2Code(utils.GetLastLines(string(output), 15))))
		return false
	}
	return true
}

func offerUpload(s *service.BotService, lang string, sent tgbotapi.Message, title, outputPath, details string) {
	content := fmt.Sprintf(i18n.Pick(lang, "🎬 Hasil: `%s`\n%s\nKlik tombol di bawah untuk upload ke Drive\\.", "🎬 Output: `%s`\n%s\nPress the button below to upload it to Drive\\."),
		utils.EscapeMarkdownV2Code(filepath.Base(outputPath)), details)
	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "📤 Upload ke Drive", "📤 Upload to Drive"), "media_m:"+s.StorePath(outputPath)),
		),
	)
	s.EditMessageWithMarkup(sent.Chat.ID, sent.MessageID, service.GetSuccessMessage(title, content), &keyboard)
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
	lang := s.GetUserLanguage(message.From.ID)
	inputPath, sent, ok := begin(s, message, i18n.Pick(lang, "Reply ke file video dengan `/extractaudio`", "Reply to a video file with `/extractaudio`"), i18n.Pick(lang, "🎵 *Mengambil audio\\.\\.\\.*", "🎵 *Extracting the audio\\.\\.\\.*"))
	if !ok {
		return
	}

	if hasAudio, err := s.HasAudioStream(inputPath); err != nil || !hasAudio {
		s.EditMessage(sent.Chat.ID, sent.MessageID, service.GetErrorMessage(i18n.Pick(lang, "TIDAK ADA AUDIO", "NO AUDIO"), i18n.Pick(lang, "Video ini tidak punya audio\\.", "This video has no audio\\.")))
		return
	}

	outputPath := withSuffix(inputPath, "_audio.mp3")
	if ffmpeg(s, lang, sent, 30*time.Minute, i18n.Pick(lang, "mengambil audio", "extract the audio"), "-i", inputPath, "-vn", "-acodec", "libmp3lame", "-q:a", "2", outputPath) {
		offerUpload(s, lang, sent, i18n.Pick(lang, "AUDIO SELESAI DIAMBIL", "AUDIO EXTRACTED"), outputPath, "")
	}
}

func HandleCompressVideo(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	inputPath, sent, ok := begin(s, message, i18n.Pick(lang, "Reply ke file video dengan `/compress [kualitas]`\n\nKualitas: low, medium, high \\(bawaan: medium\\)", "Reply to a video file with `/compress [quality]`\n\nQuality: low, medium, high \\(default: medium\\)"), i18n.Pick(lang, "🗜️ *Mengompres video\\.\\.\\.*", "🗜️ *Compressing the video\\.\\.\\.*"))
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
	if ffmpeg(s, lang, sent, 2*time.Hour, i18n.Pick(lang, "mengompres video", "compress the video"), "-i", inputPath,
		"-c:v", "libx264", "-crf", crf, "-preset", "medium",
		"-c:a", "aac", "-b:a", "128k",
		outputPath) {
		offerUpload(s, lang, sent, i18n.Pick(lang, "VIDEO SELESAI DIKOMPRES", "VIDEO COMPRESSED"), outputPath, i18n.Pick(lang, "📊 Kualitas: ", "📊 Quality: ")+utils.EscapeMarkdownV2(quality)+"\n")
	}
}

func HandleGenerateThumbnail(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	inputPath, sent, ok := begin(s, message, i18n.Pick(lang, "Reply ke file video dengan `/thumbnail [waktu]`\n\nContoh: `/thumbnail 00:01:30`", "Reply to a video file with `/thumbnail [time]`\n\nExample: `/thumbnail 00:01:30`"), i18n.Pick(lang, "🖼️ *Membuat thumbnail\\.\\.\\.*", "🖼️ *Creating the thumbnail\\.\\.\\.*"))
	if !ok {
		return
	}
	defer func() { _ = os.RemoveAll(filepath.Dir(inputPath)) }()

	timestamp := firstArg(args, "00:00:05")
	outputPath := withSuffix(inputPath, "_thumb.jpg")
	if !ffmpeg(s, lang, sent, 2*time.Minute, i18n.Pick(lang, "membuat thumbnail", "create the thumbnail"), "-i", inputPath, "-ss", timestamp, "-vframes", "1", "-q:v", "2", outputPath) {
		return
	}

	photo := tgbotapi.NewPhoto(message.Chat.ID, tgbotapi.FilePath(outputPath))
	photo.Caption = fmt.Sprintf(i18n.Pick(lang, "🖼️ Thumbnail dari `%s` pada %s", "🖼️ Thumbnail from `%s` at %s"), utils.EscapeMarkdownV2Code(filepath.Base(inputPath)), utils.EscapeMarkdownV2(timestamp))
	photo.ParseMode = tgbotapi.ModeMarkdownV2
	_, _ = s.Send(photo)

	_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(sent.Chat.ID, sent.MessageID))
}

// beginWithSubtitle is begin for commands that also need a subtitle. A message can only reply to one
// file, so the subtitle is the message itself and the command is its caption.
func beginWithSubtitle(s *service.BotService, message *tgbotapi.Message, command, status string) (videoPath, subPath string, sent tgbotapi.Message, ok bool) {
	lang := s.GetUserLanguage(message.From.ID)
	usage := fmt.Sprintf(i18n.Pick(lang, "Reply ke video dengan mengirim file subtitle \\(srt, ass, ssa, vtt\\), lalu isi caption\\-nya dengan `/%s`", "Reply to a video with a subtitle file \\(srt, ass, ssa, vtt\\) and use `/%s` as its caption"), command)
	ext := ""
	if message.Document != nil {
		ext = strings.ToLower(filepath.Ext(message.Document.FileName))
	}
	if !slices.Contains([]string{".srt", ".ass", ".ssa", ".vtt"}, ext) {
		s.Reply(message, i18n.Pick(lang, "⚠️ *Format Salah*\n\n", "⚠️ *Wrong Format*\n\n")+usage)
		return "", "", sent, false
	}

	videoPath, sent, ok = begin(s, message, usage, status)
	if !ok {
		return "", "", sent, false
	}
	// A fixed name, because it becomes part of an ffmpeg filter.
	subPath, err := s.DownloadTelegramFile(message.Document.FileID, "subtitle"+ext)
	if err != nil {
		downloadFailed(s, lang, sent, err)
		return "", "", sent, false
	}
	return videoPath, subPath, sent, true
}

func HandleEmbedSubtitle(s *service.BotService, message *tgbotapi.Message, _ string) {
	lang := s.GetUserLanguage(message.From.ID)
	videoPath, subPath, sent, ok := beginWithSubtitle(s, message, "subtitle", i18n.Pick(lang, "📝 *Menambahkan subtitle\\.\\.\\.*", "📝 *Adding the subtitle\\.\\.\\.*"))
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
	if ffmpeg(s, lang, sent, 30*time.Minute, i18n.Pick(lang, "menambahkan subtitle", "add the subtitle"), "-i", videoPath, "-i", subPath, "-c", "copy", "-c:s", codec, outputPath) {
		offerUpload(s, lang, sent, i18n.Pick(lang, "SUBTITLE DITAMBAHKAN", "SUBTITLE ADDED"), outputPath, "")
	}
}

func HandleConvertFormat(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	usage := i18n.Pick(lang, "Reply ke file dengan `/convert mkv`\n\nFormat: mp4, mkv, avi, mov, webm, mp3, aac, flac, wav", "Reply to a file with `/convert mkv`\n\nFormats: mp4, mkv, avi, mov, webm, mp3, aac, flac, wav")
	targetFormat := strings.ToLower(firstArg(args, ""))
	codecs := []string{"-c:v", "copy", "-c:a", "copy"}
	switch targetFormat {
	case "mp4", "mkv", "avi", "mov", "webm":
	case "mp3", "aac", "flac", "wav":
		codecs = []string{"-vn"}
	default:
		s.Reply(message, i18n.Pick(lang, "❌ *Format tidak didukung*\n\n", "❌ *Unsupported format*\n\n")+usage)
		return
	}

	inputPath, sent, ok := begin(s, message, usage, fmt.Sprintf(i18n.Pick(lang, "🔄 *Mengubah ke %s\\.\\.\\.*", "🔄 *Converting to %s\\.\\.\\.*"), targetFormat))
	if !ok {
		return
	}

	outputPath := withSuffix(inputPath, "_converted."+targetFormat)
	if ffmpeg(s, lang, sent, 2*time.Hour, i18n.Pick(lang, "mengubah format", "convert the file"), append(append([]string{"-i", inputPath}, codecs...), outputPath)...) {
		offerUpload(s, lang, sent, i18n.Pick(lang, "FORMAT SELESAI DIUBAH", "FILE CONVERTED"), outputPath, "")
	}
}

func HandleMediaInfo(s *service.BotService, message *tgbotapi.Message, _ string) {
	lang := s.GetUserLanguage(message.From.ID)
	inputPath, sent, ok := begin(s, message, i18n.Pick(lang, "Reply ke file media dengan `/mediainfo`", "Reply to a media file with `/mediainfo`"), i18n.Pick(lang, "🔎 *Membaca info media\\.\\.\\.*", "🔎 *Reading the media info\\.\\.\\.*"))
	if !ok {
		return
	}
	defer func() { _ = os.RemoveAll(filepath.Dir(inputPath)) }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := execCommand(ctx, "ffprobe", "-v", "quiet", "-print_format", "json", "-show_format", "-show_streams", inputPath)
	output, err := cmd.Output()
	if err != nil {
		s.EditMessage(sent.Chat.ID, sent.MessageID, fmt.Sprintf(i18n.Pick(lang, "❌ *Gagal mendapatkan info*\n\nError: %s", "❌ *Could not get the info*\n\nError: %s"), utils.EscapeMarkdownV2(i18n.Error(lang, err.Error()))))
		return
	}

	var probe service.FFProbeOutput
	if err := json.Unmarshal(output, &probe); err != nil {
		slog.Error("FFProbe JSON unmarshal failed", "error", err)
		s.EditMessage(sent.Chat.ID, sent.MessageID, i18n.Pick(lang, "❌ *Metadata file tidak bisa dibaca*", "❌ *Could not read the metadata of the file*"))
		return
	}

	s.EditMessage(sent.Chat.ID, sent.MessageID, s.FormatMediaInfo(lang, filepath.Base(inputPath), probe))
}

func HandleMediaMirrorCallback(s *service.BotService, cb *tgbotapi.CallbackQuery, parts []string) {
	lang := s.GetUserLanguage(cb.From.ID)
	if len(parts) < 2 {
		return
	}

	pathID := parts[1]
	fullPath, ok := s.GetPath(pathID)
	if !ok {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(cb.ID, i18n.Pick(lang, "❌ Link kedaluwarsa atau tidak valid!", "❌ This link has expired or is not valid!")))
		return
	}

	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(cb.ID, i18n.Pick(lang, "❌ File sudah dihapus dari server!", "❌ The file is no longer on the server!")))
		return
	}

	_, _ = s.Bot.Request(tgbotapi.NewCallback(cb.ID, i18n.Pick(lang, "📤 Memulai mirror ke Drive...", "📤 Uploading to Drive...")))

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
		s.HandleCreateTaskError(cb.Message.Chat.ID, cb.Message.MessageID, cb.From.ID, err)
		return
	}
	s.HandleAutoDelete(task)
	s.UpdateSharedDashboard(cb.Message.Chat.ID, false)
	slog.Info("Local media mirror task created", "taskID", task.ID, "path", fullPath)
}

func HandleScreenshots(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	count := 4
	_, _ = fmt.Sscanf(args, "%d", &count)
	count = max(1, min(count, 10))

	inputPath, sent, ok := begin(s, message, i18n.Pick(lang, "Reply ke video dengan `/screenshots [jumlah]`", "Reply to a video with `/screenshots [count]`"), fmt.Sprintf(i18n.Pick(lang, "📸 *Membuat %d screenshot\\.\\.\\.*", "📸 *Taking %d screenshots\\.\\.\\.*"), count))
	if !ok {
		return
	}
	defer func() { _ = os.RemoveAll(filepath.Dir(inputPath)) }()

	screenshots, err := s.GenerateScreenshotsList(inputPath, count)
	if err != nil {
		s.EditMessage(sent.Chat.ID, sent.MessageID, fmt.Sprintf(i18n.Pick(lang, "❌ *Gagal membuat screenshot*\n\nError: %s", "❌ *Could not take the screenshots*\n\nError: %s"), utils.EscapeMarkdownV2(i18n.Error(lang, err.Error()))))
		return
	}

	var mediaGroup []tgbotapi.InputMedia
	for _, ss := range screenshots {
		photo := tgbotapi.NewInputMediaPhoto(tgbotapi.FilePath(ss))
		mediaGroup = append(mediaGroup, &photo)
	}

	mediaMsg := tgbotapi.NewMediaGroup(message.Chat.ID, mediaGroup)
	_, _ = s.Send(mediaMsg)

	_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(sent.Chat.ID, sent.MessageID))
}

func HandleHardsub(s *service.BotService, message *tgbotapi.Message, _ string) {
	lang := s.GetUserLanguage(message.From.ID)
	videoPath, subPath, sent, ok := beginWithSubtitle(s, message, "hardsub", i18n.Pick(lang, "🔥 *Membakar subtitle \\(hard\\-sub\\)\\.\\.\\.*\n_Proses ini lama karena seluruh video harus di\\-encode ulang\\._", "🔥 *Burning the subtitle \\(hard\\-sub\\)\\.\\.\\.*\n_This takes longer because the whole video has to be encoded again\\._"))
	if !ok {
		return
	}

	filterPath := strings.ReplaceAll(filepath.ToSlash(subPath), ":", "\\:")
	outputPath := withSuffix(videoPath, "_hardsub"+filepath.Ext(videoPath))
	if ffmpeg(s, lang, sent, 2*time.Hour, i18n.Pick(lang, "membakar subtitle", "burn the subtitle"), "-i", videoPath,
		"-vf", fmt.Sprintf("subtitles='%s'", filterPath),
		"-c:v", "libx264", "-crf", "23", "-preset", "medium",
		"-c:a", "copy",
		outputPath) {
		offerUpload(s, lang, sent, i18n.Pick(lang, "SUBTITLE SELESAI DIBAKAR", "SUBTITLE BURNED"), outputPath, "")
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
	lang := s.GetUserLanguage(message.From.ID)
	usage := i18n.Pick(lang, "Reply ke video dengan `/rescale 1280x720` atau `/rescale 720p`", "Reply to a video with `/rescale 1280x720` or `/rescale 720p`")
	resolution := firstArg(args, "")
	scale := scaleFor(resolution)
	if scale == "" {
		s.Reply(message, i18n.Pick(lang, "❌ *Resolusi tidak valid*\n\n", "❌ *Invalid resolution*\n\n")+usage)
		return
	}

	inputPath, sent, ok := begin(s, message, usage, fmt.Sprintf(i18n.Pick(lang, "📐 *Mengubah resolusi ke %s\\.\\.\\.*", "📐 *Changing the resolution to %s\\.\\.\\.*"), resolution))
	if !ok {
		return
	}

	outputPath := withSuffix(inputPath, "_"+strings.ReplaceAll(scale, ":", "x")+filepath.Ext(inputPath))
	if ffmpeg(s, lang, sent, 2*time.Hour, i18n.Pick(lang, "mengubah resolusi", "change the resolution"), "-i", inputPath,
		"-vf", fmt.Sprintf("scale=%s:force_original_aspect_ratio=decrease,pad=%s:(ow-iw)/2:(oh-ih)/2", scale, scale),
		"-c:v", "libx264", "-crf", "23", "-preset", "medium",
		"-c:a", "copy",
		outputPath) {
		offerUpload(s, lang, sent, i18n.Pick(lang, "RESOLUSI SELESAI DIUBAH", "VIDEO RESCALED"), outputPath, i18n.Pick(lang, "📐 Resolusi: ", "📐 Resolution: ")+utils.EscapeMarkdownV2(resolution)+"\n")
	}
}
