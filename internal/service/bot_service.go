package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"zee-mirror/internal/config"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/repository"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
	"github.com/google/uuid"

	"zee-mirror/internal/uploader"
)

type BotService struct {
	SettingsRepo     repository.SettingsRepository
	DB               repository.FullRepository
	UserRepo         repository.UserRepository
	Settings         *Settings
	Bot              *tgbotapi.BotAPI
	Auth             *AuthService
	Media            *MediaService
	BatchManager     *BatchManager
	TaskManager      *TaskManager
	Config           *config.Config
	Notifications    *NotificationService
	RcloneUploader   *uploader.RcloneUploader
	OnLanguageChange func(userID int64, lang string)
	SQLDB            *sql.DB
	pathCacheClean   chan struct{}
	PathCache        sync.Map
	chatUser         sync.Map // last user who opened the status in a group
}

type cachedPath struct {
	storedAt time.Time
	path     string
}

func (s *BotService) StorePath(path string) string {
	id := uuid.New().String()[:12]
	s.PathCache.Store(id, cachedPath{storedAt: time.Now(), path: path})
	return id
}

func (s *BotService) startPathCacheCleanup() {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-s.pathCacheClean:
			return
		case <-ticker.C:
			s.removeOldPaths()
		}
	}
}

func (s *BotService) removeOldPaths() {
	s.PathCache.Range(func(key, value any) bool {
		if time.Since(value.(cachedPath).storedAt) > menuLifetime {
			s.PathCache.Delete(key)
		}
		return true
	})
}

func (s *BotService) GetPath(id string) (string, bool) {
	val, ok := s.PathCache.Load(id)
	if !ok {
		return "", false
	}
	return val.(cachedPath).path, true
}

func NewBotService(bot *tgbotapi.BotAPI, cfg *config.Config, db repository.FullRepository, sqlDB *sql.DB) *BotService {
	authService := NewAuthService(cfg, db, db)
	mediaService := NewMediaService(cfg)

	s := &BotService{
		Bot:            bot,
		Auth:           authService,
		Media:          mediaService,
		Config:         cfg,
		DB:             db,
		UserRepo:       db,
		SettingsRepo:   db,
		Settings:       NewSettings(),
		BatchManager:   NewBatchManager(),
		RcloneUploader: uploader.NewRcloneUploader(cfg),
		SQLDB:          sqlDB,
		pathCacheClean: make(chan struct{}),
	}

	go s.startPathCacheCleanup()

	ctx := context.Background()
	if val, err := db.Get(ctx, "auto_delete_messages"); err == nil {
		s.Settings.AutoDeleteMessages = (val == "true")
	}
	if val, err := db.Get(ctx, "default_mode"); err == nil {
		s.Settings.DefaultMode = val
	}
	if val, err := db.Get(ctx, "ytdlp_quality"); err == nil {
		s.Settings.YTDLPQuality = val
	}

	// Without ":" rclone would use a folder on this server.
	if val, err := db.Get(ctx, "rclone_dest"); err == nil && strings.Contains(val, ":") {
		slog.Info("Using the upload destination from /setstorage", "dest", val)
		cfg.SetDest(val)
	}

	processFunc := func(task *Task) {
		s.processTask(task)
	}

	refreshFunc := func(chatID int64, forceNew bool) {
		s.UpdateSharedDashboard(chatID, forceNew)
	}

	tm := NewTaskManager(bot, cfg, processFunc, refreshFunc, db, sqlDB, authService)
	tm.StopDuplicate = cfg.StopDuplicate
	s.TaskManager = tm
	tm.Language = s.GetUserLanguage
	tm.OnCancel = func(task *Task) {
		if snapshot := task.GetSnapshot(); snapshot.NotifyURL != "" {
			go s.notifyTaskWebhook(snapshot)
		}
	}

	var alertChannelID int64
	if alertCh, err := db.Get(ctx, "alert_channel_id"); err == nil {
		_, _ = fmt.Sscanf(alertCh, "%d", &alertChannelID)
	}
	s.Notifications = NewNotificationService(bot, alertChannelID, cfg.OwnerID)

	s.seedUsers(ctx)

	tm.Start()
	go s.startDiskCleanupWorker()
	go s.startDatabaseCleanupWorker()
	s.StartResourceMonitor()

	return s
}

// shutdownWait leaves time to close the database before Docker kills the bot (stop_grace_period).
const shutdownWait = 20 * time.Second

func (s *BotService) Shutdown() {
	if s.TaskManager != nil {
		slog.Info("Shutting down TaskManager, cancelling active tasks...")

		// Closed before cancelling, so tasks can tell a shutdown from a user cancel and keep their files.
		close(s.TaskManager.ShutdownChan)

		activeTasks := s.TaskManager.GetActiveTasks()
		for _, task := range activeTasks {
			if task.CancelFunc != nil {
				task.CancelFunc()
			}
		}

		stopped := make(chan struct{})
		go func() {
			s.TaskManager.Wg.Wait()
			close(stopped)
		}()
		select {
		case <-stopped:
			slog.Info("All tasks stopped.")
		case <-time.After(shutdownWait):
			slog.Warn("Some tasks did not stop in time")
		}
	}

	if s.DB != nil {
		if closer, ok := s.DB.(interface{ Close() error }); ok {
			slog.Info("Closing database connection...")
			_ = closer.Close()
		}
	}
}

func (s *BotService) AutoDeleteMessage(chatID int64, messageID int, delay time.Duration) {
	if s.Settings == nil {
		return
	}

	s.Settings.Mu.RLock()
	active := s.Settings.AutoDeleteMessages
	s.Settings.Mu.RUnlock()

	if !active || messageID == 0 {
		return
	}

	go func() {
		if delay > 0 {
			time.Sleep(delay)
		}
		deleteCmd := tgbotapi.NewDeleteMessage(chatID, messageID)
		_, _ = s.Bot.Request(deleteCmd)
	}()
}

func (s *BotService) HandleAutoDelete(task *Task) {
	if s.Settings == nil {
		return
	}

	s.Settings.Mu.RLock()
	active := s.Settings.AutoDeleteMessages
	s.Settings.Mu.RUnlock()

	if !active {
		return
	}

	if task.MessageID != 0 {
		go func() {
			deleteCmd := tgbotapi.NewDeleteMessage(task.ChatID, task.MessageID)
			_, _ = s.Bot.Request(deleteCmd)
		}()
	}

	if task.ReplyMessageID != 0 {
		go func() {
			deleteCmd := tgbotapi.NewDeleteMessage(task.ChatID, task.ReplyMessageID)
			_, _ = s.Bot.Request(deleteCmd)
		}()
	}
}

func (s *BotService) AutoDeleteCommandAndReply(message *tgbotapi.Message) {
	s.AutoDeleteMessage(message.Chat.ID, message.MessageID, 0)
	if message.ReplyToMessage != nil && !IsMediaMessage(message.ReplyToMessage) {
		s.AutoDeleteMessage(message.Chat.ID, message.ReplyToMessage.MessageID, 0)
	}
}
func (s *BotService) HandleCreateTaskError(chatID int64, messageID int, userID int64, err error) {
	lang := s.GetUserLanguage(userID)
	slog.Info("HandleCreateTaskError called", "chatID", chatID, "error", err)

	text := ""
	if errors.Is(err, domain.ErrDuplicateTask) {
		text = fmt.Sprintf(i18n.Pick(lang, "⚠️ *Download Dibatalkan*\n\n%s", "⚠️ *Download Cancelled*\n\n%s"), utils.EscapeMarkdownV2(i18n.Error(lang, err.Error())))
	} else {
		text = fmt.Sprintf(i18n.Pick(lang, "❌ *Gagal membuat task:*\n%s", "❌ *Could not create the task:*\n%s"), utils.EscapeMarkdownV2(i18n.Error(lang, err.Error())))
	}

	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = MarkdownV2
	msg.ReplyParameters.MessageID = messageID

	if _, err := s.Send(msg); err != nil {
		slog.Error("Failed to send error message", "error", err)
	}
}
func (s *BotService) GetFileWithFallback(fileID string) (tgbotapi.File, bool, error) {
	type result struct {
		err  error
		file tgbotapi.File
	}

	type offResult struct {
		err  error
		file tgbotapi.File
	}

	done := make(chan result, 1)
	go func() {
		tgFile, err := s.Bot.GetFile(tgbotapi.FileConfig{FileID: fileID})
		done <- result{file: tgFile, err: err}
	}()

	// The local Bot API downloads the whole file from Telegram's CDN before
	// answering getFile (--local mode). Large files (hundreds of MB to 2GB)
	// can take several minutes on the first fetch, so use a generous timeout
	// (configurable via TG_GETFILE_TIMEOUT) instead of the official API's 20MB window.
	timeout := time.Duration(s.Config.TGGetFileTimeout) * time.Second
	select {
	case <-time.After(timeout):
		slog.Warn("GetFile timed out from local TG API", "fileID", fileID)
	case res := <-done:
		if res.err == nil {
			return res.file, false, nil
		}
		if s.Config.TelegramAPI == "" {
			return res.file, false, res.err
		}
		slog.Warn("Failed to get file from local TG API, retrying with official API...", "error", res.err, "fileID", fileID)
	}

	offDone := make(chan offResult, 1)
	go func() {
		offBot, offErr := tgbotapi.NewBotAPI(s.Bot.Token)
		if offErr != nil {
			offDone <- offResult{err: offErr}
			return
		}
		offFile, offErr := offBot.GetFile(tgbotapi.FileConfig{FileID: fileID})
		offDone <- offResult{file: offFile, err: offErr}
	}()

	select {
	case <-time.After(60 * time.Second):
		slog.Warn("GetFile timed out from official TG API", "fileID", fileID)
		return tgbotapi.File{}, false, fmt.Errorf("timeout resolving Telegram file: %s", fileID)
	case offRes := <-offDone:
		if offRes.err != nil {
			// The official API cannot serve files above 20MB ("file is too
			// big"). If the local API finished fetching meanwhile, prefer its
			// result over a misleading error.
			select {
			case localRes := <-done:
				if localRes.err == nil {
					slog.Info("Local TG API resolved file after official API rejected it", "fileID", fileID)
					return localRes.file, false, nil
				}
				slog.Warn("Local TG API also failed to resolve file", "fileID", fileID, "error", localRes.err)
			default:
			}
			return tgbotapi.File{}, false, offRes.err
		}
		slog.Info("Successfully retrieved file info from official API", "fileID", fileID, "path", offRes.file.FilePath)
		return offRes.file, true, nil
	}
}
