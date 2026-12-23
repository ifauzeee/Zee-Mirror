package service

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"zee-mirror/internal/domain"

	"zee-mirror/internal/config"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

type FFProbeOutput struct {
	Streams []FFStream `json:"streams"`
	Format  FFFormat   `json:"format"`
}

type FFStream struct {
	Tags               map[string]string `json:"tags,omitempty"`
	CodecName          string            `json:"codec_name"`
	CodecType          string            `json:"codec_type"`
	DisplayAspectRatio string            `json:"display_aspect_ratio,omitempty"`
	PixFmt             string            `json:"pix_fmt,omitempty"`
	RFrameRate         string            `json:"r_frame_rate,omitempty"`
	BitRate            string            `json:"bit_rate,omitempty"`
	ChannelLayout      string            `json:"channel_layout,omitempty"`
	SampleRate         string            `json:"sample_rate,omitempty"`
	Index              int               `json:"index"`
	Width              int               `json:"width,omitempty"`
	Height             int               `json:"height,omitempty"`
	Channels           int               `json:"channels,omitempty"`
}

type FFFormat struct {
	Filename   string `json:"filename"`
	FormatName string `json:"format_name"`
	Duration   string `json:"duration"`
	Size       string `json:"size"`
	BitRate    string `json:"bit_rate"`
	NbStreams  int    `json:"nb_streams"`
}

type MediaService struct {
	Config *config.Config
}

func NewMediaService(cfg *config.Config) *MediaService {
	return &MediaService{
		Config: cfg,
	}
}

func (s *MediaService) HasAudioStream(inputPath string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := execCommand(ctx, "ffprobe", "-v", "error", "-select_streams", "a", "-show_entries", "stream=index", "-of", "csv=p=0", inputPath)
	output, err := cmd.Output()
	if err != nil {
		return false, err
	}

	return len(strings.TrimSpace(string(output))) > 0, nil
}

func (s *MediaService) GenerateScreenshotsList(inputPath string, count int) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Minute)
	defer cancel()

	cleanInput := filepath.Clean(inputPath)
	durationCmd := execCommand(ctx, "ffprobe", "-v", "error", "-show_entries", "format=duration", //nolint:gosec
		"-of", "default=noprint_wrappers=1:nokey=1", "file:"+cleanInput)
	durationOutput, err := durationCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to get duration: %w", err)
	}

	var duration float64
	if _, err := fmt.Sscanf(strings.TrimSpace(string(durationOutput)), "%f", &duration); err != nil {
		return nil, fmt.Errorf("failed to parse duration: %w", err)
	}

	if duration <= 0 {
		return nil, fmt.Errorf("invalid video duration")
	}

	interval := duration / float64(count+1)
	baseName := strings.TrimSuffix(cleanInput, filepath.Ext(cleanInput))

	var screenshots []string
	for i := 1; i <= count; i++ {
		timestamp := interval * float64(i)
		outputPath := fmt.Sprintf("%s_ss%d.jpg", baseName, i)
		cleanOutput := filepath.Clean(outputPath)

		shotCtx, shotCancel := context.WithTimeout(context.Background(), 30*time.Second)

		cmd := execCommand(shotCtx, "ffmpeg", "-ss", fmt.Sprintf("%.2f", timestamp), //nolint:gosec
			"-i", "file:"+cleanInput, "-vframes", "1", "-q:v", "2", "file:"+cleanOutput, "-y")

		if err := cmd.Run(); err != nil {
			slog.Warn("Failed to generate screenshot", "index", i, "error", err)
			shotCancel()
			continue
		}
		shotCancel()
		screenshots = append(screenshots, outputPath)
	}

	if len(screenshots) == 0 {
		return nil, domain.ErrInternal
	}

	return screenshots, nil
}

func (s *MediaService) FormatMediaInfo(lang, filename string, info FFProbeOutput) string {
	var content strings.Builder

	fmt.Fprintf(&content, "📄 *File:* `%s`\n", utils.EscapeMarkdownV2Code(filename))
	size, _ := strconv.ParseInt(info.Format.Size, 10, 64)
	fmt.Fprintf(&content, i18n.Pick(lang, "⚖️ *Ukuran:* `%s`\n", "⚖️ *Size:* `%s`\n"), utils.EscapeMarkdownV2Code(utils.FormatBytes(size)))

	durationSec, _ := strconv.ParseFloat(info.Format.Duration, 64)
	duration := time.Duration(durationSec * float64(time.Second))
	fmt.Fprintf(&content, i18n.Pick(lang, "🕒 *Durasi:* `%s`\n", "🕒 *Duration:* `%s`\n"), utils.EscapeMarkdownV2Code(utils.FormatDuration(duration)))

	bitrate, _ := strconv.ParseInt(info.Format.BitRate, 10, 64)
	fmt.Fprintf(&content, i18n.Pick(lang, "📊 *Bitrate Total:* `%s/s`\n", "📊 *Overall Bitrate:* `%s/s`\n"), utils.EscapeMarkdownV2Code(utils.FormatBytes(bitrate/8)))
	fmt.Fprintf(&content, "📦 *Format:* `%s`\n", utils.EscapeMarkdownV2Code(info.Format.FormatName))

	videoCount := 0
	audioCount := 0
	for _, st := range info.Streams {
		switch st.CodecType {
		case "video":
			videoCount++
			fmt.Fprintf(&content, i18n.Pick(lang, "\n🎬 *VIDEO \\#%d*\n", "\n🎬 *VIDEO STREAM \\#%d*\n"), videoCount)
			fmt.Fprintf(&content, " • *Codec:* `%s`\n", utils.EscapeMarkdownV2Code(st.CodecName))
			fmt.Fprintf(&content, i18n.Pick(lang, " • *Resolusi:* `%dx%d`\n", " • *Resolution:* `%dx%d`\n"), st.Width, st.Height)
			if st.DisplayAspectRatio != "" {
				fmt.Fprintf(&content, i18n.Pick(lang, " • *Rasio Aspek:* `%s`\n", " • *Aspect Ratio:* `%s`\n"), utils.EscapeMarkdownV2Code(st.DisplayAspectRatio))
			}
			fmt.Fprintf(&content, i18n.Pick(lang, " • *Format Piksel:* `%s`\n", " • *Pixel Format:* `%s`\n"), utils.EscapeMarkdownV2Code(st.PixFmt))
			fpsParts := strings.Split(st.RFrameRate, "/")
			if len(fpsParts) == 2 {
				f1, _ := strconv.ParseFloat(fpsParts[0], 64)
				f2, _ := strconv.ParseFloat(fpsParts[1], 64)
				if f2 > 0 {
					fmt.Fprintf(&content, " • *Frame Rate:* `%.2f fps`\n", f1/f2)
				}
			}
		case "audio":
			audioCount++
			fmt.Fprintf(&content, i18n.Pick(lang, "\n🎵 *AUDIO \\#%d*\n", "\n🎵 *AUDIO STREAM \\#%d*\n"), audioCount)
			fmt.Fprintf(&content, " • *Codec:* `%s`\n", utils.EscapeMarkdownV2Code(st.CodecName))
			fmt.Fprintf(&content, i18n.Pick(lang, " • *Kanal:* `%d` \\(%s\\)\n", " • *Channels:* `%d` \\(%s\\)\n"), st.Channels, utils.EscapeMarkdownV2(st.ChannelLayout))
			sampleRate, _ := strconv.ParseInt(st.SampleRate, 10, 64)
			fmt.Fprintf(&content, " • *Sample Rate:* `%.1f kHz`\n", float64(sampleRate)/1000.0)
			if st.BitRate != "" {
				abr, _ := strconv.ParseInt(st.BitRate, 10, 64)
				fmt.Fprintf(&content, " • *Bitrate:* `%s/s`\n", utils.EscapeMarkdownV2Code(utils.FormatBytes(abr/8)))
			}
		}
	}

	content.WriteString("\n━━━━━━━━━━━━━━━━━━━━━━")

	return ProfessionalMessage(i18n.Pick(lang, "✨ INFO MEDIA ✨", "✨ MEDIA INFO ✨"), content.String())
}

// resolveTelegramFile returns where a file can be read: a path if the local Bot API shares its folder
// with the bot, otherwise a link. Both contain the bot token and must not be stored or shown.
func (s *BotService) resolveTelegramFile(fileID string) (file tgbotapi.File, localPath, link string, err error) {
	file, isOfficial, err := s.GetFileWithFallback(fileID)
	if err != nil {
		return file, "", "", err
	}
	if filepath.IsAbs(file.FilePath) {
		for _, path := range []string{file.FilePath, strings.Replace(file.FilePath, "/var/lib/telegram-bot-api", s.Config.DownloadDir, 1)} {
			if _, statErr := os.Stat(path); statErr == nil {
				return file, path, "", nil
			}
		}
	}
	return file, "", s.GetFileLink(file, isOfficial), nil
}

// DownloadTelegramFile puts a file in a new media_<id> folder, which the disk cleanup removes later.
func (s *BotService) DownloadTelegramFile(fileID, fileName string) (string, error) {
	file, localPath, link, err := s.resolveTelegramFile(fileID)
	if err != nil {
		return "", err
	}

	// ffmpeg would read a leading "-" as an option.
	if fileName = strings.TrimLeft(utils.SafeFileName(fileName), "-"); fileName == "" {
		fileName = filepath.Base(file.FilePath)
	}
	root, err := filepath.Abs(s.Config.DownloadDir)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "media_"+newTaskID())
	if err = os.MkdirAll(dir, 0750); err != nil {
		return "", err
	}

	path := filepath.Join(dir, fileName)
	if localPath != "" {
		err = os.Symlink(localPath, path)
	} else {
		err = utils.DownloadFile(context.Background(), link, path)
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return path, nil
}

func (s *BotService) HasAudioStream(inputPath string) (bool, error) {
	return s.Media.HasAudioStream(inputPath)
}

func (s *BotService) GenerateScreenshotsList(inputPath string, count int) ([]string, error) {
	return s.Media.GenerateScreenshotsList(inputPath, count)
}

func (s *BotService) FormatMediaInfo(lang, filename string, info FFProbeOutput) string {
	return s.Media.FormatMediaInfo(lang, filename, info)
}
