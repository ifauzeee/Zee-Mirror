package service

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/internal/metrics"
	"zee-mirror/internal/organizer"
	"zee-mirror/internal/uploader"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func (s *BotService) UploadWithRclone(task *Task) error {
	task.SetStatus(StatusUploading)
	task.SetProgress(0)
	s.updateTaskStatus(task)

	err := s.RcloneUploader.Upload(task.Ctx, &task.Task, func(up uploader.ProgressUpdate) {
		task.UpdateFromUploadProgress(up)
		s.updateTaskStatus(task)
	})

	if err != nil {
		return err
	}

	task.SetProgress(100)
	return nil
}

// uploadFile reports how much of the file was read and stops when the task is cancelled.
type uploadFile struct {
	ctx    context.Context
	onRead func(n int)
	path   string
}

func (f uploadFile) NeedsUpload() bool { return true }

func (f uploadFile) SendData() string { return "" }

func (f uploadFile) UploadData() (string, io.Reader, error) {
	file, err := os.Open(f.path)
	return filepath.Base(f.path), &uploadReader{ReadCloser: file, file: f}, err
}

type uploadReader struct {
	io.ReadCloser
	file uploadFile
}

func (r *uploadReader) Read(p []byte) (int, error) {
	if err := r.file.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.ReadCloser.Read(p)
	r.file.onRead(n)
	return n, err
}

// uploadProgress shows the progress of sending size bytes to the Bot API server, about once per second.
func (s *BotService) uploadProgress(task *Task, size int64) func(n int) {
	var sent int64
	start := time.Now()
	last := start
	return func(n int) {
		sent += int64(n)
		if sent < size && time.Since(last) < time.Second {
			return
		}
		last = time.Now()
		speed := int64(float64(sent) / max(time.Since(start).Seconds(), 0.001))
		up := uploader.ProgressUpdate{UploadedSize: sent, TotalSize: size, Progress: float64(sent) / float64(size) * 100, Speed: speed}
		if speed > 0 {
			up.ETA = time.Duration((size-sent)/speed) * time.Second
		}
		task.UpdateFromUploadProgress(up)
		if sent >= size { // our own Bot API server still has to pass the file on
			task.Update(func() { task.ProcessingMessage = "Mengirim ke Telegram..." })
		}
		s.updateTaskStatus(task)
	}
}

// mediaDuration returns the length in seconds, or 0 if it is unknown.
func mediaDuration(ctx context.Context, path string) int {
	out, err := execCommand(ctx, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", "file:"+path).Output()
	if err != nil {
		return 0
	}
	seconds, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	return int(seconds)
}

func (s *BotService) UploadToTelegram(task *Task) error {
	task.SetStatus(StatusUploading)
	task.SetProgress(0)
	s.updateTaskStatus(task)
	startTime := time.Now()

	filePath := task.LocalPath
	if filePath == "" {
		return fmt.Errorf("%w: no local file to upload", domain.ErrInvalidInput)
	}

	info, err := os.Stat(filePath)
	if err != nil {
		return fmt.Errorf("%w: failed to stat file: %w", domain.ErrStorage, err)
	}

	if info.IsDir() {
		return fmt.Errorf("%w: cannot upload directory to telegram directly, please zip it first", domain.ErrInvalidInput)
	}

	if info.Size() > domain.MaxTelegramUploadSize {
		return fmt.Errorf("%w: file too large for telegram (max 2000 MB)", domain.ErrInvalidInput)
	}

	file := uploadFile{path: filePath, ctx: task.Ctx, onRead: s.uploadProgress(task, info.Size())}
	caption := "📄 " + task.FileName

	var msg tgbotapi.Chattable
	switch {
	case organizer.IsVideoFile(filePath):
		video := tgbotapi.NewVideo(task.ChatID, file)
		video.Caption = caption
		video.Duration = mediaDuration(task.Ctx, filePath)
		video.SupportsStreaming = true

		if thumb, errThumb := GenerateThumbnail(task.Ctx, filePath, s.TaskManager.DownloadDir, 320); errThumb == nil {
			video.Thumb = tgbotapi.FilePath(thumb)
			defer func() {
				if errRemove := os.Remove(thumb); errRemove != nil {
					slog.Warn("Failed to remove thumbnail", "error", errRemove, "path", thumb)
				}
			}()
		}

		msg = video
	case organizer.IsAudioFile(filePath):
		audio := tgbotapi.NewAudio(task.ChatID, file)
		audio.Caption = caption
		audio.Duration = mediaDuration(task.Ctx, filePath)
		msg = audio
	default:
		doc := tgbotapi.NewDocument(task.ChatID, file)
		doc.Caption = caption
		msg = doc
	}

	sentMsg, err := s.Send(msg)
	if err != nil {
		metrics.UploadDuration.WithLabelValues("telegram", "failed").Observe(time.Since(startTime).Seconds())
		return fmt.Errorf("%w: telegram upload failed: %w", domain.ErrExternal, err)
	}
	metrics.UploadDuration.WithLabelValues("telegram", "success").Observe(time.Since(startTime).Seconds())

	var fileID string
	switch {
	case sentMsg.Document != nil:
		fileID = sentMsg.Document.FileID
	case sentMsg.Video != nil:
		fileID = sentMsg.Video.FileID
	case sentMsg.Audio != nil:
		fileID = sentMsg.Audio.FileID
	case sentMsg.Animation != nil:
		fileID = sentMsg.Animation.FileID
	default:
		if len(sentMsg.Photo) > 0 {
			fileID = sentMsg.Photo[0].FileID
		}
	}

	task.CompleteTelegramUpload(sentMsg.MessageID, info.Size(), fileID)

	return nil
}
