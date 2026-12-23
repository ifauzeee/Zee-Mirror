package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"zee-mirror/internal/domain"
	apperrors "zee-mirror/internal/errors"
	"zee-mirror/internal/uploader"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type BatchTask struct {
	CreatedAt   time.Time
	CompletedAt time.Time
	Ctx         context.Context
	ID          string
	Name        string
	Password    string
	Error       string
	RemoteURL   string
	DownloadDir string
	Status      TaskStatus
	CancelFunc  context.CancelFunc
	SubTasks    []*Task
	URLs        []string
	Mu          sync.RWMutex
	TotalSize   int64
	UserID      int64
	ChatID      int64
	Progress    float64
	Completed   int
	Failed      int
	Priority    int
}

type BatchManager struct {
	Batches       map[string]*BatchTask
	PriorityQueue []*BatchTask
	Mu            sync.RWMutex
}

func NewBatchManager() *BatchManager {
	return &BatchManager{
		Batches:       make(map[string]*BatchTask),
		PriorityQueue: make([]*BatchTask, 0),
	}
}

type BatchOptions struct {
	Name     string
	Password string
	URLs     []string
	Priority int
	ZipAll   bool
}

// parseBatchArguments reads "-name My files -z" from any line and one URL per line. A name reaches to the
// next option or the end of its line.
func parseBatchArguments(args string) *BatchOptions {
	options := &BatchOptions{Priority: 5}

	for line := range strings.Lines(args) {
		words := strings.Fields(line)
		for i := 0; i < len(words); i++ {
			value := ""
			if i+1 < len(words) {
				value = words[i+1]
			}
			switch word := words[i]; {
			case word == "-n" || word == "-name":
				var name []string
				for i+1 < len(words) && !strings.HasPrefix(words[i+1], "-") && !utils.IsValidURL(words[i+1]) {
					i++
					name = append(name, words[i])
				}
				options.Name = strings.Join(name, " ")
			case word == "-z" || word == "-zip":
				options.ZipAll = true
			case word == "-p":
				options.Password = value
				i++
			case word == "-priority":
				if priority, err := strconv.Atoi(value); err == nil {
					options.Priority = max(1, min(priority, 10))
				}
				i++
			case utils.IsValidURL(word):
				options.URLs = append(options.URLs, word)
			}
		}
	}

	return options
}

func (s *BotService) HandleBatch(message *tgbotapi.Message, args string) {
	if args == "" {
		s.sendBatchHelp(message.Chat.ID)
		return
	}

	if err := s.CheckQuota(message.From.ID); err != nil {
		s.HandleCreateTaskError(message.Chat.ID, message.MessageID, err)
		return
	}

	options := parseBatchArguments(args)

	if len(options.URLs) == 0 {
		msg := tgbotapi.NewMessage(message.Chat.ID, "❌ *Error*\n\nTidak ada URL valid yang ditemukan\\.\n\nGunakan `/batch` untuk melihat cara penggunaan\\.")
		msg.ParseMode = MarkdownV2
		_, _ = s.Send(msg)
		return
	}
	// The whole command counts as one request.
	if err := s.TaskManager.checkRate(message.From.ID); err != nil {
		s.HandleCreateTaskError(message.Chat.ID, message.MessageID, err)
		return
	}

	if !options.ZipAll {
		msg := tgbotapi.NewMessage(message.Chat.ID, fmt.Sprintf("🔄 *Creating %d regular tasks\\.\\.\\.*", len(options.URLs)))
		msg.ParseMode = MarkdownV2
		_, _ = s.Send(msg)

		if rejected := s.createBatchedTasks(message, options.URLs); len(rejected) > 0 {
			const shown = 10
			text := fmt.Sprintf("%d dari %d URL tidak diproses:\n%s", len(rejected), len(options.URLs), strings.Join(rejected[:min(shown, len(rejected))], "\n"))
			if len(rejected) > shown {
				text += fmt.Sprintf("\n(%d lainnya)", len(rejected)-shown)
			}
			msg := tgbotapi.NewMessage(message.Chat.ID, text)
			msg.LinkPreviewOptions.IsDisabled = true
			_, _ = s.Send(msg)
		}

		s.UpdateSharedDashboard(message.Chat.ID, true)
		return
	}

	if options.Name == "" {
		options.Name = fmt.Sprintf("batch_%s", time.Now().Format("20060102_150405"))
	}

	batch := s.createBatchTask(options, message.Chat.ID, message.From.ID)

	s.UpdateSharedDashboard(message.Chat.ID, true)

	go s.processBatchTask(batch)

	slog.Info("Batch task created", "batchID", batch.ID, "count", len(options.URLs), "priority", options.Priority)
}

// createBatchedTasks starts one normal task per URL and returns "URL: reason" for those it could not start.
func (s *BotService) createBatchedTasks(message *tgbotapi.Message, urls []string) (rejected []string) {
	for i, url := range urls {
		task, err := s.TaskManager.CreateTask(NewTask{
			Type: TypeMirror, URL: url, FileName: utils.GetFileNameFromURL(url), Batched: true,
			ChatID: message.Chat.ID, UserID: message.From.ID,
		})
		if errors.Is(err, apperrors.ErrQuotaExceeded) {
			for _, rest := range urls[i:] {
				rejected = append(rejected, fmt.Sprintf("%s: %v", utils.TruncateString(rest, 200), err))
			}
			break
		}
		if err != nil {
			rejected = append(rejected, fmt.Sprintf("%s: %v", utils.TruncateString(url, 200), err))
			continue
		}
		slog.Info("Batch sub-task created", "taskID", task.ID, "url", url)
	}
	return rejected
}

func (s *BotService) updateBatchStatus(batch *BatchTask) {
	s.UpdateSharedDashboard(batch.ChatID, false)
}

func (s *BotService) sendBatchHelp(chatID int64) {
	helpText := `📦 *Batch Download System*

*Penggunaan:*
` + "```" + `
/batch
URL1
URL2
URL3
` + "```" + `

*Flags Opsional:*
• ` + "`-name <nama>`" + ` \- Nama batch
• ` + "`-z`" + ` atau ` + "`-zip`" + ` \- Zip semua hasil
• ` + "`-p <password>`" + ` \- Password untuk zip
• ` + "`-priority <1-10>`" + ` \- Prioritas \(default: 5\)

*Contoh:*
` + "```" + `
/batch -name MyDownloads -z
https://example.com/file1.zip
https://example.com/file2.mp4
https://example.com/file3.7z
` + "```" + `

*Fitur:*
✅ Download multiple URL sekaligus
✅ Zip semua hasil dalam satu archive
✅ Queue management dengan prioritas
✅ Progress tracking per\-file dan total`
	msg := tgbotapi.NewMessage(chatID, helpText)
	msg.ParseMode = MarkdownV2
	_, _ = s.Send(msg)
}

func (s *BotService) createBatchTask(options *BatchOptions, chatID, userID int64) *BatchTask {
	ctx, cancel := context.WithCancel(context.Background())

	batchID := newTaskID()
	downloadDir := filepath.Join(s.TaskManager.DownloadDir, "batch_"+batchID)

	batch := &BatchTask{
		ID:          batchID,
		Name:        options.Name,
		URLs:        options.URLs,
		Status:      StatusQueued,
		ChatID:      chatID,
		UserID:      userID,
		CreatedAt:   time.Now(),
		Password:    options.Password,
		Priority:    options.Priority,
		Ctx:         ctx,
		CancelFunc:  cancel,
		DownloadDir: downloadDir,
	}

	for i, url := range options.URLs {
		// Every item counts, so a batch cannot be larger than what is left of the daily limit.
		if err := s.CheckQuota(userID); err != nil {
			batch.URLs = options.URLs[:i]
			s.HandleCreateTaskError(chatID, 0, fmt.Errorf("%w, %d dari %d URL diproses", err, i, len(options.URLs)))
			break
		}
		batch.SubTasks = append(batch.SubTasks, s.createBatchSubTask(batch, url, i))
	}

	s.BatchManager.Mu.Lock()
	s.BatchManager.Batches[batch.ID] = batch
	s.BatchManager.PriorityQueue = append(s.BatchManager.PriorityQueue, batch)

	sort.Slice(s.BatchManager.PriorityQueue, func(i, j int) bool {
		return s.BatchManager.PriorityQueue[i].Priority > s.BatchManager.PriorityQueue[j].Priority
	})
	s.BatchManager.Mu.Unlock()

	return batch
}

func (s *BotService) processBatchTask(batch *BatchTask) {
	slog.Info("Processing batch task", "batchID", batch.ID, "count", len(batch.URLs))
	defer s.cleanupBatch(batch)

	if err := s.runBatch(batch); err != nil {
		batch.SetError(err.Error()) // keeps the status of a cancelled batch
	} else {
		batch.SetStatus(StatusCompleted)
	}
	s.updateBatchStatus(batch)
	if !batch.isCancelled() {
		s.sendBatchCompletionMessage(batch)
	}
}

func (s *BotService) runBatch(batch *BatchTask) error {
	if err := os.MkdirAll(batch.DownloadDir, 0750); err != nil {
		return fmt.Errorf("%w: failed to create batch directory: %v", domain.ErrStorage, err)
	}

	batch.SetStatus(StatusDownloading)
	s.updateBatchStatus(batch)

	var wg sync.WaitGroup
	for _, subTask := range batch.SubTasks {
		wg.Go(func() {
			// Shared with all other tasks, so a batch cannot exceed the limit for downloads at once.
			select {
			case s.TaskManager.Semaphore <- struct{}{}:
				defer func() { <-s.TaskManager.Semaphore }()
			case <-subTask.Ctx.Done():
			}
			err := subTask.Ctx.Err()
			if err == nil {
				err = s.downloadBatchItem(batch, subTask)
			}

			batch.Mu.Lock()
			if err != nil {
				slog.Error("Batch sub-task failed", "batchID", batch.ID, "taskID", subTask.ID, "error", err)
				subTask.SetError(err.Error())
				batch.Failed++
			} else {
				subTask.SetStatus(StatusCompleted)
				batch.Completed++
			}
			batch.Progress = float64(batch.Completed+batch.Failed) / float64(len(batch.SubTasks)) * 100
			batch.Mu.Unlock()
			s.updateBatchStatus(batch)
		})
	}
	wg.Wait()

	if err := batch.Ctx.Err(); err != nil {
		return err
	}
	if batch.Completed == 0 {
		return fmt.Errorf("%w: tidak ada file yang berhasil diunduh", domain.ErrExternal)
	}

	batch.SetStatus(StatusZipping)
	s.updateBatchStatus(batch)
	zipPath, err := s.zipBatchResults(batch)
	if err != nil {
		return fmt.Errorf("zip gagal: %w", err)
	}

	batch.SetStatus(StatusUploading)
	s.updateBatchStatus(batch)
	return s.uploadBatchResults(batch, zipPath)
}

func (s *BotService) createBatchSubTask(batch *BatchTask, url string, index int) *Task {
	ctx, cancel := context.WithCancel(batch.Ctx)

	fileName := utils.GetFileNameFromURL(url)
	if fileName == UnknownFile {
		fileName = fmt.Sprintf("file_%d", index+1)
	}

	task := &Task{
		Task: domain.Task{
			ID:         fmt.Sprintf("%s_%d", batch.ID, index+1),
			Type:       TypeLeech,
			Status:     StatusQueued,
			URL:        url,
			FileName:   fileName,
			ChatID:     batch.ChatID,
			UserID:     batch.UserID,
			CreatedAt:  time.Now(),
			Ctx:        ctx,
			CancelFunc: cancel,
		},
		DB: s.TaskManager.DB,
	}

	_ = task.SaveToDB()

	return task
}

func (s *BotService) downloadBatchItem(batch *BatchTask, task *Task) error {
	task.SetStatus(StatusDownloading)

	taskDir := filepath.Join(batch.DownloadDir, task.ID)
	if err := os.MkdirAll(taskDir, 0750); err != nil {
		return fmt.Errorf("%w: failed to create task directory: %v", domain.ErrStorage, err)
	}

	err := s.withDiskSpace(task.Ctx, func(ctx context.Context, _ context.CancelCauseFunc) error {
		return s.engineFor(task.URL).Download(ctx, &task.Task, taskDir, task.UpdateFromProgressUpdate)
	})
	if err != nil {
		return err
	}

	path := findDownloadedFile(taskDir, task.Quality)
	if path == "" {
		return fmt.Errorf("%w: no file downloaded", domain.ErrNotFound)
	}
	size, err := utils.CalculateDirSize(path)
	if err != nil {
		return fmt.Errorf("%w: %v", domain.ErrStorage, err)
	}
	task.Update(func() {
		task.LocalPath = path
		task.FileName = filepath.Base(path)
		task.TotalSize, task.DownloadedSize, task.Progress = size, size, 100
	})
	return nil
}

func (s *BotService) zipBatchResults(batch *BatchTask) (string, error) {
	outputDir := filepath.Join(s.TaskManager.DownloadDir, "batch_"+batch.ID+"_output")
	if err := os.MkdirAll(outputDir, 0750); err != nil {
		return "", fmt.Errorf("%w: failed to create output directory: %v", domain.ErrStorage, err)
	}
	zipPath := filepath.Join(outputDir, utils.SanitizeFileName(batch.Name)+".zip")

	err := s.withDiskSpace(batch.Ctx, func(ctx context.Context, _ context.CancelCauseFunc) error {
		return zipWithPassword(ctx, batch.Password, zipPath, batch.DownloadDir+"/*", "-r")
	})
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(zipPath); err == nil {
		batch.TotalSize = info.Size()
	}
	return zipPath, nil
}

func (s *BotService) uploadBatchResults(batch *BatchTask, zipPath string) error {
	upload := domain.Task{ID: batch.ID, FileName: filepath.Base(zipPath), LocalPath: zipPath, UserID: batch.UserID}
	if err := s.RcloneUploader.Upload(batch.Ctx, &upload, func(uploader.ProgressUpdate) {}); err != nil {
		return fmt.Errorf("upload gagal: %w", err)
	}
	batch.RemoteURL = upload.RemoteURL
	slog.Info("Batch upload completed", "batchID", batch.ID)
	return nil
}

func (s *BotService) sendBatchCompletionMessage(batch *BatchTask) {
	duration := batch.CompletedAt.Sub(batch.CreatedAt)

	title := `✅ *Batch Download Selesai\!*`
	if batch.Status == StatusFailed {
		title = "❌ *Batch Download Gagal*\n\n" + utils.EscapeMarkdownV2(utils.TruncateString(batch.Error, 300))
	}
	text := title + fmt.Sprintf(`

🏷️ *Name:* %s
📊 *Total Files:* %d
✅ *Berhasil:* %d
❌ *Gagal:* %d
📦 *Total Size:* %s
⏱️ *Duration:* %s`,
		utils.EscapeMarkdownV2(batch.Name),
		len(batch.URLs),
		batch.Completed,
		batch.Failed,
		utils.EscapeMarkdownV2(utils.FormatBytes(batch.TotalSize)),
		utils.EscapeMarkdownV2(utils.FormatDuration(duration)),
	)

	if batch.RemoteURL != "" {
		text += fmt.Sprintf("\n\n🔗 *Link:* [Download](%s)", escapeLinkURL(batch.RemoteURL))
	}

	msg := tgbotapi.NewMessage(batch.ChatID, text)
	msg.ParseMode = MarkdownV2

	_, _ = s.Send(msg)
}

// escapeLinkURL escapes what MarkdownV2 requires inside the round brackets of a link.
func escapeLinkURL(url string) string {
	return strings.NewReplacer(`\`, `\\`, ")", `\)`).Replace(url)
}

func (s *BotService) cleanupBatch(batch *BatchTask) {
	if batch.DownloadDir != "" {
		_ = os.RemoveAll(batch.DownloadDir)
	}

	outputDir := filepath.Join(s.TaskManager.DownloadDir, "batch_"+batch.ID+"_output")
	_ = os.RemoveAll(outputDir)

	go func() {
		time.Sleep(1 * time.Hour)
		s.BatchManager.Mu.Lock()
		delete(s.BatchManager.Batches, batch.ID)
		for i, b := range s.BatchManager.PriorityQueue {
			if b.ID == batch.ID {
				s.BatchManager.PriorityQueue = append(s.BatchManager.PriorityQueue[:i], s.BatchManager.PriorityQueue[i+1:]...)
				break
			}
		}
		s.BatchManager.Mu.Unlock()
	}()
}

func (b *BatchTask) isCancelled() bool {
	b.Mu.RLock()
	defer b.Mu.RUnlock()
	return b.Status == StatusCancelled
}

func (b *BatchTask) SetStatus(status TaskStatus) {
	b.Mu.Lock()
	defer b.Mu.Unlock()
	// Cancel wins, mirroring the Task seam.
	if b.Status == StatusCancelled && status != StatusCancelled {
		return
	}
	b.Status = status
	if isTerminalStatus(status) {
		b.CompletedAt = time.Now()
	}
}

func (b *BatchTask) SetError(err string) {
	b.Mu.Lock()
	b.Error = err
	b.Mu.Unlock()
	b.SetStatus(StatusFailed)
}

// Cancel terminates the batch and its sub-tasks via context propagation,
// then records the terminal state. Idempotent: late completions cannot
// overwrite the cancellation.
func (b *BatchTask) Cancel() bool {
	if b.CancelFunc != nil {
		b.CancelFunc()
	}
	b.Mu.Lock()
	defer b.Mu.Unlock()
	if isTerminalStatus(b.Status) {
		return false
	}
	b.Status = StatusCancelled
	b.CompletedAt = time.Now()
	return true
}

func (m *BatchManager) subTaskOwner(taskID string) (userID int64, found bool) {
	m.Mu.RLock()
	defer m.Mu.RUnlock()

	for _, batch := range m.Batches {
		for _, sub := range batch.SubTasks {
			if sub.ID == taskID {
				return batch.UserID, true
			}
		}
	}
	return 0, false
}

func (m *BatchManager) CancelSubTask(taskID string) bool {
	m.Mu.RLock()
	defer m.Mu.RUnlock()

	for _, batch := range m.Batches {
		batch.Mu.RLock()
		for _, sub := range batch.SubTasks {
			if sub.ID == taskID {
				sub.Cancel(StatusCancelled)
				batch.Mu.RUnlock()
				return true
			}
		}
		batch.Mu.RUnlock()
	}
	return false
}
