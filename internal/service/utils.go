package service

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"zee-mirror/internal/domain"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// GenerateThumbnail saves a frame of the video, at most size pixels wide and high.
func GenerateThumbnail(ctx context.Context, videoPath, downloadDir string, size int) (string, error) {
	videoPath = filepath.Clean(videoPath)
	if rel, err := filepath.Rel(downloadDir, videoPath); err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("%w: video path is not within allowed directory", domain.ErrUnauthorized)
	}

	thumbnailPath := videoPath + ".jpg"
	scale := fmt.Sprintf("scale=w='min(%d,iw)':h='min(%d,ih)':force_original_aspect_ratio=decrease", size, size)
	for _, second := range []string{"5", "0"} { // short videos have no fifth second
		err := execCommand(ctx, "ffmpeg", "-ss", second, "-i", videoPath, "-frames:v", "1", "-vf", scale, "-q:v", "2", thumbnailPath, "-y").Run()
		if err != nil {
			continue
		}
		if _, err = os.Stat(thumbnailPath); err == nil { // past the end ffmpeg succeeds without a picture
			return thumbnailPath, nil
		}
	}
	return "", fmt.Errorf("%w: no thumbnail for %s", domain.ErrExternal, filepath.Base(videoPath))
}

func IsMediaMessage(msg *tgbotapi.Message) bool {
	if msg == nil {
		return false
	}
	return msg.Document != nil ||
		msg.Video != nil ||
		msg.Audio != nil ||
		msg.Voice != nil ||
		msg.VideoNote != nil ||
		msg.Animation != nil ||
		len(msg.Photo) > 0 ||
		msg.Sticker != nil
}

func (s *BotService) EditMessage(chatID int64, msgID int, text string) {
	editMsg := tgbotapi.NewEditMessageText(chatID, msgID, text)
	editMsg.ParseMode = MarkdownV2
	_, err := s.Send(editMsg)
	if err != nil {
		slog.Warn("Failed to edit message", "error", err)
	}
}

func (s *BotService) EditMessageWithMarkup(chatID int64, msgID int, text string, markup *tgbotapi.InlineKeyboardMarkup) {
	editMsg := tgbotapi.NewEditMessageText(chatID, msgID, text)
	editMsg.ReplyMarkup = markup
	editMsg.ParseMode = MarkdownV2
	_, err := s.Send(editMsg)
	if err != nil {
		slog.Warn("Failed to edit message with markup", "error", err)
	}
}

func (s *BotService) GetFileLink(file tgbotapi.File, isOfficial bool) string {
	if s.Config.TelegramAPI != "" && !isOfficial {
		apiFormat := s.Config.TelegramAPI
		if strings.Contains(apiFormat, "/bot%s/%s") {
			apiFormat = strings.Replace(apiFormat, "/bot%s/%s", "/file/bot%s/%s", 1)
		} else {
			apiFormat = strings.TrimSuffix(apiFormat, "/") + "/file/bot%s/%s"
		}

		filePath := strings.TrimLeft(file.FilePath, "/")
		return fmt.Sprintf(apiFormat, s.Config.BotToken, filePath)
	}
	return file.Link(s.Config.BotToken)
}

func (s *BotService) ExtractFileFromReply(reply *tgbotapi.Message) (string, string, int64) {
	var fileID, fileName string
	var fileSize int64

	switch {
	case reply.Document != nil:
		fileID = reply.Document.FileID
		fileName = reply.Document.FileName
		fileSize = int64(reply.Document.FileSize)
	case reply.Video != nil:
		fileID = reply.Video.FileID
		fileName = reply.Video.FileName
		fileSize = int64(reply.Video.FileSize)
		if fileName == "" {
			fileName = fmt.Sprintf("video_%d.mp4", time.Now().Unix())
		}
	case reply.Audio != nil:
		fileID = reply.Audio.FileID
		fileName = reply.Audio.FileName
		fileSize = int64(reply.Audio.FileSize)
		if fileName == "" {
			fileName = fmt.Sprintf("audio_%d.mp3", time.Now().Unix())
		}
	case reply.Voice != nil:
		fileID = reply.Voice.FileID
		fileName = fmt.Sprintf("voice_%d.ogg", time.Now().Unix())
		fileSize = int64(reply.Voice.FileSize)
	case reply.VideoNote != nil:
		fileID = reply.VideoNote.FileID
		fileName = fmt.Sprintf("video_note_%d.mp4", time.Now().Unix())
		fileSize = int64(reply.VideoNote.FileSize)
	case reply.Animation != nil:
		fileID = reply.Animation.FileID
		fileName = reply.Animation.FileName
		fileSize = int64(reply.Animation.FileSize)
		if fileName == "" {
			fileName = fmt.Sprintf("animation_%d.mp4", time.Now().Unix())
		}
	case len(reply.Photo) > 0:
		photo := reply.Photo[len(reply.Photo)-1]
		fileID = photo.FileID
		fileName = fmt.Sprintf("photo_%d.jpg", time.Now().Unix())
		fileSize = int64(photo.FileSize)
	}

	return fileID, fileName, fileSize
}

func GetErrorMessage(title string, err any) string {
	var errMsg string
	switch e := err.(type) {
	case error:
		errMsg = e.Error()
	case string:
		errMsg = e
	default:
		errMsg = fmt.Sprintf("%v", e)
	}
	return fmt.Sprintf("❌ *%s*\n\n%s", title, errMsg)
}

func GetSuccessMessage(title, content string) string {
	return fmt.Sprintf("✅ *%s*\n\n%s", title, content)
}
