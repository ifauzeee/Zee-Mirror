package service

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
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
		task, err := s.TaskManager.CreateTask(NewTask{
			Type: taskType, URL: taskURL, FileName: fileName, TotalSize: fileSize, Dests: dests,
			Zip: zip, Unzip: unzip, Password: password, Quality: quality,
			ChatID: message.Chat.ID, MessageID: message.MessageID, ReplyID: replyID, UserID: message.From.ID,
		})
		if err != nil {
			s.HandleCreateTaskError(message.Chat.ID, message.MessageID, message.From.ID, err)
			return
		}
		s.HandleAutoDelete(task)
		s.UpdateSharedDashboard(message.Chat.ID, true)
		slog.Info("Telegram download task created (Async)", "taskID", task.ID, "type", taskType)
		return
	}

	path, err := s.DownloadTelegramFile(fileID, fileName)
	if err != nil {
		lang := s.GetUserLanguage(message.From.ID)
		errText := utils.RedactToken(err.Error())
		slog.Error("Failed to get file from Telegram", "error", errText, "fileID", fileID)
		msgText := fmt.Sprintf("❌ *Error:* %s", utils.EscapeMarkdownV2(i18n.Error(lang, errText)))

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
		s.failTask(task, fmt.Sprintf("Failed to resolve Telegram file: %v", err))
		s.cleanupTask(task)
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

// localFileStall is how long a file that is still being written may stay the same size.
var localFileStall = time.Minute

// HandleLocalFileDownload continues with a file that is already on this machine. It is linked into the
// task folder, not copied.
func (s *BotService) HandleLocalFileDownload(task *Task, sourcePath, outputDir string) {
	fail := func(format string, args ...any) {
		s.failTask(task, fmt.Sprintf(format, args...))
		s.cleanupTask(task)
	}

	var expectedSize int64
	task.Read(func() { expectedSize = task.TotalSize })

	lastSize, lastGrowth := int64(-1), time.Now()
	for {
		info, err := os.Stat(sourcePath)
		if err != nil {
			fail("Local file not found: %v", err)
			return
		}
		if info.IsDir() {
			fail("Local file is a folder")
			return
		}
		size := info.Size()
		if size >= expectedSize {
			task.Update(func() {
				task.TotalSize, task.DownloadedSize, task.Progress = size, size, 100
			})
			break
		}
		if size != lastSize {
			lastSize, lastGrowth = size, time.Now()
		} else if time.Since(lastGrowth) > localFileStall {
			fail("Local file stopped growing at %s/%s", utils.FormatBytes(size), utils.FormatBytes(expectedSize))
			return
		}
		task.Update(func() {
			task.DownloadedSize = size
			task.Progress = float64(size) / float64(expectedSize) * 100
		})
		s.updateTaskStatus(task)

		select {
		case <-task.Ctx.Done():
			s.cleanupTask(task)
			return
		case <-time.After(time.Second):
		}
	}

	name := task.FileName
	if name == "" || name == UnknownFile {
		name = filepath.Base(sourcePath)
	}
	link := filepath.Join(outputDir, name)
	_ = os.Remove(link) // left over from before a restart
	source, err := filepath.Abs(sourcePath)
	if err == nil {
		err = os.Symlink(source, link)
	}
	if err != nil {
		fail("Failed to open local file: %v", err)
		return
	}
	s.HandlePostDownload(task, outputDir)
}

const maxCookiesFile = 1 << 20

// SaveCookies installs a cookies.txt that an admin sent to the bot.
func (s *BotService) SaveCookies(message *tgbotapi.Message) {
	lang := s.GetUserLanguage(message.From.ID)
	// The file can sign in to websites as the sender, so it should not stay in the chat.
	defer func() { _, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(message.Chat.ID, message.MessageID)) }()

	path, err := s.DownloadTelegramFile(message.Document.FileID, message.Document.FileName)
	if err == nil {
		defer func() { _ = os.RemoveAll(filepath.Dir(path)) }()
		err = installCookies(path, filepath.Join(s.Config.ConfigDir, "cookies.txt"))
	}
	if err != nil {
		slog.Error("Failed to save cookies.txt", "error", utils.RedactToken(err.Error()))
		s.Reply(message, GetErrorMessage("COOKIES", utils.EscapeMarkdownV2(i18n.Error(lang, utils.RedactToken(err.Error())))))
		return
	}
	s.Reply(message, GetSuccessMessage("COOKIES", i18n.Pick(lang, "File cookies\\.txt disimpan dan dipakai untuk unduhan berikutnya\\.", "cookies\\.txt was saved and is used for the next downloads\\.")))
}

func installCookies(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if info.Size() > maxCookiesFile {
		return fmt.Errorf("%w: cookies.txt is larger than 1 MB", domain.ErrInvalidInput)
	}
	content, err := os.ReadFile(src) // #nosec G304 -- a file the bot just downloaded
	if err != nil {
		return err
	}
	if !strings.Contains(string(content), "\t") {
		return fmt.Errorf("%w: not a cookies.txt in Netscape format", domain.ErrInvalidInput)
	}
	return os.WriteFile(dst, content, 0o600) // #nosec G703 -- dst is a fixed name in the config folder
}
