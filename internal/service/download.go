package service

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func (s *BotService) HandleTelegramFileDownload(message *tgbotapi.Message, fileID, fileName string, fileSize int64, taskType TaskType, zip, unzip bool, password, quality string, dests ...string) {
	if strings.HasSuffix(strings.ToLower(fileName), ".torrent") {
		taskType = TypeTorrent
	}

	replyID := 0
	if message.ReplyToMessage != nil {
		replyID = message.ReplyToMessage.MessageID
	}

	if taskType != TypeTorrent {
		taskURL := "tgfileid://" + fileID
		task, err := s.TaskManager.CreateTask(taskType, taskURL, fileName, message.Chat.ID, message.MessageID, replyID, message.From.ID, zip, unzip, password, quality, fileSize, "", false, dests...)
		if err != nil {
			s.HandleCreateTaskError(message.Chat.ID, message.MessageID, err)
			return
		}
		s.HandleAutoDelete(task)
		s.UpdateSharedDashboard(message.Chat.ID, true)
		slog.Info("Telegram download task created (Async)", "taskID", task.ID, "type", taskType)
		return
	}

	path, err := s.DownloadTelegramFile(fileID, fileName)
	if err != nil {
		errText := utils.RedactToken(err.Error())
		slog.Error("Failed to get file from Telegram", "error", errText, "fileID", fileID)
		lang := s.GetUserLanguage(message.From.ID)
		msgText := fmt.Sprintf("❌ *Error:* %s", utils.EscapeMarkdownV2(errText))

		if strings.Contains(errText, "file is too big") {
			msgText += i18n.T(lang, "telegram_file_limit")
		}

		msg := tgbotapi.NewMessage(message.Chat.ID, msgText)
		msg.ParseMode = MarkdownV2
		_, _ = s.Send(msg)
		return
	}

	s.ShowTorrentSelectionMenu(message, "file://"+path, fileName, zip, unzip, password, replyID)
}

// downloadTelegramTask fetches a file sent to the bot. The task keeps its tgfileid:// URL, because the
// real link and the local path both contain the bot token.
func (s *BotService) downloadTelegramTask(task *Task, fileID, outputDir string) {
	task.SetStatus(StatusFetching)
	s.updateTaskStatus(task)

	file, localPath, link, err := s.resolveTelegramFile(fileID)
	if err != nil {
		task.SetError(fmt.Sprintf("Failed to resolve Telegram file: %v", err))
		s.updateTaskStatus(task)
		return
	}
	task.Update(func() {
		if task.TotalSize == 0 {
			task.TotalSize = int64(file.FileSize)
		}
	})
	task.SetStatus(StatusDownloading)

	if localPath != "" {
		s.HandleLocalFileDownload(task, localPath, outputDir)
		return
	}

	name := task.FileName
	if name == "" || name == UnknownFile {
		name = filepath.Base(file.FilePath)
	}
	if err := utils.DownloadFile(task.Ctx, link, filepath.Join(outputDir, name)); err != nil {
		if s.TaskManager.IsShuttingDown() {
			return
		}
		task.SetError(fmt.Sprintf("Failed to download Telegram file: %v", err))
		s.updateTaskStatus(task)
		s.cleanupTask(task)
		return
	}
	s.HandlePostDownload(task, outputDir)
}

func (s *BotService) HandleLocalFileDownload(task *Task, sourcePath, outputDir string) {
	var expectedSize int64
	task.Read(func() {
		expectedSize = task.TotalSize
	})

	s.updateTaskStatus(task)

	lastUpdate := time.Now()
	var sameSizeCount int
	var lastSize int64

	for {
		info, err := os.Stat(sourcePath)
		if err != nil {
			task.SetError(fmt.Sprintf("Local file not found: %v", err))
			s.updateTaskStatus(task)
			return
		}

		currentSize := info.Size()

		if expectedSize > 0 {
			if currentSize >= expectedSize {
				break
			}

			if time.Since(lastUpdate) >= 1*time.Second {
				task.Update(func() {
					task.DownloadedSize = currentSize
					if expectedSize > 0 {
						task.Progress = float64(currentSize) / float64(expectedSize) * 100
					}
				})
				s.updateTaskStatus(task)
				lastUpdate = time.Now()
			}
		} else {
			break
		}

		if currentSize == lastSize {
			sameSizeCount++
		} else {
			sameSizeCount = 0
		}
		lastSize = currentSize

		select {
		case <-task.Ctx.Done():
			return
		case <-time.After(1 * time.Second):
		}
	}

	info, err := os.Stat(sourcePath)
	if err != nil {
		task.SetError(fmt.Sprintf("Local file not found: %v", err))
		s.updateTaskStatus(task)
		return
	}

	fileName := task.FileName
	if fileName == "" || fileName == UnknownFile {
		fileName = filepath.Base(sourcePath)
	}
	destPath := filepath.Join(outputDir, fileName)

	task.Update(func() {
		task.TotalSize = info.Size()
		task.DownloadedSize = 0
		task.Progress = 0
	})
	s.updateTaskStatus(task)

	cleanedSource := filepath.Clean(sourcePath)
	source, err := os.Open(cleanedSource)
	if err != nil {
		task.SetError(fmt.Sprintf("Failed to open source file: %v", err))
		s.updateTaskStatus(task)
		return
	}
	defer func() { _ = source.Close() }()

	cleanedDest := filepath.Clean(destPath)
	dest, err := os.Create(cleanedDest)
	if err != nil {
		task.SetError(fmt.Sprintf("Failed to create destination file: %v", err))
		s.updateTaskStatus(task)
		return
	}
	defer func() { _ = dest.Close() }()

	buf := make([]byte, 32*1024)
	var copied int64
	startTime := time.Now()
	lastUpdate = time.Now()

	task.Update(func() {
		task.DownloadedSize = 0
		task.Progress = 0
	})
	s.updateTaskStatus(task)

	for {
		nr, readErr := source.Read(buf)
		if nr > 0 {
			nw, writeErr := dest.Write(buf[0:nr])
			if nw > 0 {
				copied += int64(nw)
			}
			if writeErr != nil {
				task.SetError(fmt.Sprintf("Failed to copy file: %v", writeErr))
				s.updateTaskStatus(task)
				return
			}
			if nr != nw {
				task.SetError("Failed to copy file: short write")
				s.updateTaskStatus(task)
				return
			}
		}

		if time.Since(lastUpdate) >= 1*time.Second {
			task.Update(func() {
				task.DownloadedSize = copied
				if task.TotalSize > 0 {
					task.Progress = float64(copied) / float64(task.TotalSize) * 100
				}
				elapsed := time.Since(startTime).Seconds()
				if elapsed > 0 {
					task.Speed = int64(float64(copied) / elapsed)
					if task.Speed > 0 && task.TotalSize > 0 {
						remaining := task.TotalSize - copied
						task.ETA = time.Duration(remaining/task.Speed) * time.Second
					}
				}
			})
			s.updateTaskStatus(task)
			lastUpdate = time.Now()
		}

		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			task.SetError(fmt.Sprintf("Failed to copy file: %v", readErr))
			s.updateTaskStatus(task)
			return
		}
	}

	task.Update(func() {
		task.DownloadedSize = task.TotalSize
		task.Progress = 100
	})
	s.updateTaskStatus(task)

	s.HandlePostDownload(task, outputDir)
}
