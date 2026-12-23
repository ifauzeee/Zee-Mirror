package service

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"maps"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"
	"zee-mirror/internal/config"
	"zee-mirror/internal/database"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/downloader"
	"zee-mirror/internal/metrics"
	"zee-mirror/internal/queue"
	"zee-mirror/internal/recovery"
	"zee-mirror/internal/repository"
	"zee-mirror/internal/uploader"
	"zee-mirror/pkg/utils"
	"zee-mirror/plugins/registry"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/google/uuid"
)

type TaskStatus = domain.TaskStatus

const (
	StatusQueued      = domain.StatusQueued
	StatusDownloading = domain.StatusDownloading
	StatusFetching    = domain.StatusFetching
	StatusExtracting  = domain.StatusExtracting
	StatusZipping     = domain.StatusZipping
	StatusUploading   = domain.StatusUploading
	StatusCompleted   = domain.StatusCompleted
	StatusFailed      = domain.StatusFailed
	StatusCancelled   = domain.StatusCancelled
	StatusExpired     = domain.StatusExpired
)

type TaskType = domain.TaskType

const (
	TypeMirror     = domain.TypeMirror
	TypeLeech      = domain.TypeLeech
	TypeYTDLP      = domain.TypeYTDLP
	TypeYTDLPLeech = domain.TypeYTDLPLeech
	TypeTorrent    = domain.TypeTorrent
	TypeClone      = domain.TypeClone
	TypeViking     = domain.TypeViking
	TypePlaylist   = domain.TypePlaylist
)

const (
	MarkdownV2   = "MarkdownV2"
	UnknownFile  = "unknown_file"
	UnlimitedStr = "Unlimited"

	ModeLeech = "leech"
	CmdClose  = "close"

	IconFolder = "📁"
	IconFile   = "📄"
	IconOK     = "✅ OK"
	IconError  = "❌ ERROR"

	CleanupInterval = 30 * time.Minute
	menuLifetime    = time.Hour // how long buttons under a message keep working
)

type Task struct {
	DB repository.TaskRepository
	domain.Task
}

type TaskSnapshot = domain.TaskSnapshot

// YTDLPSession waits for the user to pick a quality.
type YTDLPSession struct {
	CreatedAt time.Time
	Request   NewTask
}

type TorrentSession = domain.TorrentSession

type TorrentFile = domain.TorrentFile

type TaskManager struct {
	DB                   repository.TaskRepository
	Aria2Engine          downloader.DownloadEngine
	YTDLPEngine          downloader.MediaDownloader
	LastTasksCount       map[int64]int
	ShutdownChan         chan struct{}
	Tasks                map[string]*Task
	Queue                *queue.PriorityQueue
	QueueSignal          chan struct{}
	RateLimiter          *queue.UserRateLimiter
	LastStatusMsg        map[int64]int
	StatusPages          map[int64]int
	YTDLPSessions        map[string]*YTDLPSession
	TorrentSessions      map[string]*TorrentSession
	LastDashUpdateAt     map[int64]time.Time
	LastDashProgressSum  map[int64]float64
	Bot                  *tgbotapi.BotAPI
	Config               *config.Config
	Auth                 Authorizer
	ProcessTaskFunc      func(*Task)
	RefreshDashboardFunc func(int64, bool)
	OnCancel             func(*Task)
	CheckpointManager    *recovery.CheckpointManager
	Scheduler            *Scheduler
	Semaphore            chan struct{}
	ConfigDir            string
	DownloadDir          string
	Wg                   sync.WaitGroup
	Mu                   sync.RWMutex
	StatusMu             sync.Mutex
	StopDuplicate        bool
}

func NewTaskManager(bot *tgbotapi.BotAPI, cfg *config.Config, processTaskFunc func(*Task), refreshDashboardFunc func(int64, bool), db repository.TaskRepository, sqlDB *sql.DB, auth Authorizer) *TaskManager {
	aria2Engine, _ := registry.CreateDownloadEngine("aria2", cfg)
	ytdlpEngine, _ := registry.CreateMediaDownloader("ytdlp", cfg)

	tm := &TaskManager{
		Tasks:                make(map[string]*Task),
		Queue:                queue.NewPriorityQueue(),
		QueueSignal:          make(chan struct{}, 1000),
		RateLimiter:          queue.NewUserRateLimiterWithDB(5, 10, sqlDB),
		Semaphore:            make(chan struct{}, cfg.MaxConcurrentDownloads),
		DownloadDir:          cfg.DownloadDir,
		ConfigDir:            cfg.ConfigDir,
		YTDLPSessions:        make(map[string]*YTDLPSession),
		TorrentSessions:      make(map[string]*TorrentSession),
		ShutdownChan:         make(chan struct{}),
		Bot:                  bot,
		DB:                   db,
		LastStatusMsg:        make(map[int64]int),
		StatusPages:          make(map[int64]int),
		ProcessTaskFunc:      processTaskFunc,
		RefreshDashboardFunc: refreshDashboardFunc,
		Aria2Engine:          aria2Engine,
		YTDLPEngine:          ytdlpEngine,
		LastDashUpdateAt:     make(map[int64]time.Time),
		LastDashProgressSum:  make(map[int64]float64),
		LastTasksCount:       make(map[int64]int),
		Config:               cfg,
		Auth:                 auth,
	}

	if dbInstance, ok := db.(*database.DB); ok {
		tm.CheckpointManager = recovery.NewCheckpointManager(dbInstance)
	}

	if db != nil {
		ctx := context.Background()
		activeTasks, err := db.GetActive(ctx)
		if err == nil {
			for _, rt := range activeTasks {
				task := taskFromRecord(rt, db, cfg.MaxRetries)

				if tm.CheckpointManager != nil {
					if cp, err := tm.CheckpointManager.GetCheckpoint(task.ID); err == nil && cp != nil {
						task.DownloadedSize = cp.DownloadedBytes
						task.TotalSize = cp.TotalBytes
						task.Progress = cp.Progress
						slog.Info("Restored task from checkpoint", "taskID", task.ID, "progress", task.Progress)
					}
				}

				tm.Tasks[task.ID] = task
				tm.Queue.Enqueue(task, queue.PriorityLow)
				select {
				case tm.QueueSignal <- struct{}{}:
				default:
				}
			}
			slog.Info("Loaded active tasks from database", "count", len(activeTasks))
		}
	}

	tm.Scheduler = NewScheduler(db, tm)
	return tm
}

// Start begins to run tasks, including those from before a restart. Everything ProcessTaskFunc uses must be
// ready by then.
func (tm *TaskManager) Start() {
	for range tm.Config.MaxConcurrentDownloads {
		go tm.worker()
	}

	go tm.startAutoRefresh()
	go tm.startCleanup()
	go tm.startRateLimitPersist()
	tm.Scheduler.Start()
}

func (tm *TaskManager) startAutoRefresh() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-tm.ShutdownChan:
			return
		case <-ticker.C:
			tm.Mu.RLock()
			hasActive := len(tm.LastStatusMsg) > 0
			tm.Mu.RUnlock()
			if hasActive {
				tm.refreshActiveDashboards()
			}
		}
	}
}

func (tm *TaskManager) refreshActiveDashboards() {
	tm.Mu.RLock()
	var chats []int64
	for chatID := range tm.LastStatusMsg {
		chats = append(chats, chatID)
	}
	tm.Mu.RUnlock()

	for _, chatID := range chats {
		if tm.RefreshDashboardFunc != nil {
			tm.RefreshDashboardFunc(chatID, false)
		}
	}
}

func (tm *TaskManager) startCleanup() {
	ticker := time.NewTicker(CleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-tm.ShutdownChan:
			return
		case <-ticker.C:
			tm.cleanupTerminalTasks()
		}
	}
}

func (tm *TaskManager) cleanupTerminalTasks() {
	cutoff := time.Now().Add(-CleanupInterval)

	tm.Mu.Lock()
	var toRemove []string
	activeChats := make(map[int64]struct{})
	for id, task := range tm.Tasks {
		var isTerminal bool
		var completedAt time.Time
		var chatID int64
		task.Read(func() {
			isTerminal = isTerminalStatus(task.Status)
			completedAt = task.CompletedAt
			chatID = task.ChatID
		})
		if isTerminal && !completedAt.IsZero() && completedAt.Before(cutoff) {
			toRemove = append(toRemove, id)
			continue
		}
		activeChats[chatID] = struct{}{}
	}

	for _, id := range toRemove {
		delete(tm.Tasks, id)
	}

	for chatID := range tm.LastStatusMsg {
		if _, ok := activeChats[chatID]; !ok {
			delete(tm.LastStatusMsg, chatID)
			delete(tm.StatusPages, chatID)
			delete(tm.LastDashUpdateAt, chatID)
			delete(tm.LastDashProgressSum, chatID)
			delete(tm.LastTasksCount, chatID)
		}
	}

	maps.DeleteFunc(tm.YTDLPSessions, func(_ string, s *YTDLPSession) bool { return time.Since(s.CreatedAt) > menuLifetime })
	maps.DeleteFunc(tm.TorrentSessions, func(_ string, s *TorrentSession) bool { return time.Since(s.CreatedAt) > menuLifetime })
	tm.Mu.Unlock()

	if len(toRemove) > 0 {
		slog.Info("Cleaned up terminal tasks from memory", "count", len(toRemove))
	}
}

func (tm *TaskManager) startRateLimitPersist() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-tm.ShutdownChan:
			return
		case <-ticker.C:
			tm.RateLimiter.Persist()
		}
	}
}

// isPrivileged routes queue privilege through the Authorizer seam; bare
// managers in tests fall back to the env-based check with identical semantics.
func (tm *TaskManager) isPrivileged(userID int64) bool {
	if tm.Auth != nil {
		return tm.Auth.IsPrivileged(userID)
	}
	return isEnvPrivileged(tm.Config, userID)
}

// isTerminalStatus is the single seam for terminal-state checks shared by
// Task, BatchTask, and cleanup paths.
func isTerminalStatus(s TaskStatus) bool {
	return s == StatusCompleted || s == StatusFailed || s == StatusCancelled || s == StatusExpired
}

func (tm *TaskManager) validateTaskConstraints(n NewTask) error {
	if err := tm.checkQuota(n.UserID); err != nil {
		return err
	}

	if tm.StopDuplicate {
		tm.Mu.RLock()
		for _, t := range tm.Tasks {
			var isFinished, sameURL, sameQuality bool
			t.Read(func() {
				isFinished = isTerminalStatus(t.Status)
				sameURL = t.URL == n.URL
				sameQuality = t.Quality == n.Quality
			})

			if !isFinished && sameURL && sameQuality {
				tm.Mu.RUnlock()
				return fmt.Errorf("%w: ID %s", domain.ErrDuplicateTask, t.ID)
			}
		}
		tm.Mu.RUnlock()

		if tm.DB != nil && !tm.isPrivileged(n.UserID) {
			oldTask, errDB := tm.DB.GetCompletedTaskByURL(context.Background(), n.URL, n.Quality)
			if errDB == nil && oldTask != nil {
				return fmt.Errorf("%w: file already exists in cloud/database", domain.ErrDuplicateTask)
			}
		}
	}

	if n.Batched {
		return nil
	}
	return tm.checkRate(n.UserID)
}

func (tm *TaskManager) checkRate(userID int64) error {
	if !tm.RateLimiter.Allow(userID) {
		return fmt.Errorf("%w: limit %d tasks/min exceeded", domain.ErrLimitExceeded, tm.RateLimiter.PerMinute())
	}
	return nil
}

// checkQuota enforces the daily limits and access period. Tasks from the web dashboard have no user.
func (tm *TaskManager) checkQuota(userID int64) error {
	if tm.Auth == nil || userID == 0 {
		return nil
	}
	return tm.Auth.CheckQuota(userID)
}

// newTaskID has no "-": Telegram ends a command there, which broke the /cancel_<id> links.
func newTaskID() string {
	return strings.ReplaceAll(uuid.New().String(), "-", "")[:12]
}

// NewTask is what the user asked for.
type NewTask struct {
	URL           string
	FileName      string
	Password      string
	Quality       string
	SubtitleLangs string
	Type          TaskType
	Dests         []string // main and second upload destination, both optional
	ChatID        int64
	UserID        int64
	TotalSize     int64
	MessageID     int
	ReplyID       int
	Zip           bool
	Unzip         bool
	Hardsub       bool
	Batched       bool // part of one command that already passed the per-minute limit
}

func (tm *TaskManager) newTask(ctx context.Context, n NewTask) *Task {
	fileName := utils.SafeFileName(n.FileName)
	ctx, cancel := context.WithCancel(ctx)
	task := &Task{
		Task: domain.Task{
			ID:             newTaskID(),
			Type:           n.Type,
			Status:         StatusQueued,
			URL:            n.URL,
			FileName:       fileName,
			OrigFileName:   fileName,
			ChatID:         n.ChatID,
			MessageID:      n.MessageID,
			ReplyMessageID: n.ReplyID,
			UserID:         n.UserID,
			Zip:            n.Zip,
			Unzip:          n.Unzip,
			Password:       n.Password,
			Quality:        n.Quality,
			CreatedAt:      time.Now().UTC(),
			Ctx:            ctx,
			CancelFunc:     cancel,
			TotalSize:      n.TotalSize,
			MaxRetries:     tm.Config.MaxRetries,
			SubtitleLangs:  n.SubtitleLangs,
			Hardsub:        n.Hardsub,
		},
		DB: tm.DB,
	}
	if len(n.Dests) > 0 {
		task.Dest = n.Dests[0]
	}
	if len(n.Dests) > 1 {
		task.Dest2 = n.Dests[1]
	}
	return task
}

func (tm *TaskManager) add(task *Task) {
	tm.Mu.Lock()
	tm.Tasks[task.ID] = task
	tm.Mu.Unlock()
	_ = task.SaveToDB() // logs its own error
}

func (tm *TaskManager) enqueue(task *Task, priority int) {
	tm.add(task)
	tm.Queue.Enqueue(task, priority)
	select {
	case tm.QueueSignal <- struct{}{}:
	default:
	}
}

func (tm *TaskManager) CreateTask(n NewTask) (*Task, error) {
	// file:// and tgfileid:// only come from the bot itself.
	if !utils.IsValidURL(n.URL) && !strings.HasPrefix(n.URL, "file://") && !strings.HasPrefix(n.URL, "tgfileid://") {
		return nil, fmt.Errorf("%w: invalid URL", domain.ErrInvalidInput)
	}
	if err := tm.validateTaskConstraints(n); err != nil {
		return nil, err
	}

	priority := queue.PriorityNormal
	if tm.isPrivileged(n.UserID) {
		priority = queue.PriorityHigh
	}
	task := tm.newTask(context.Background(), n)
	tm.enqueue(task, priority)
	return task, nil
}

// CreatePlaylistParentTask adds the task that stands for the whole playlist. n.FileName is its title.
func (tm *TaskManager) CreatePlaylistParentTask(n NewTask, totalItems int) (*Task, error) {
	if err := tm.checkQuota(n.UserID); err != nil {
		return nil, err
	}
	task := tm.newTask(context.Background(), n)
	task.Type = TypePlaylist
	task.Status = StatusDownloading
	task.PlaylistCount = totalItems
	tm.add(task)
	return task, nil
}

// CreatePlaylistSubTask queues one video. It takes the chat, user and destinations from the parent.
func (tm *TaskManager) CreatePlaylistSubTask(parent *Task, n NewTask, index, total int) (*Task, error) {
	if parent.IsCancelled() {
		return nil, domain.ErrTaskCancelled
	}
	if err := tm.checkQuota(parent.UserID); err != nil {
		return nil, err
	}
	n.ChatID, n.UserID, n.Dests = parent.ChatID, parent.UserID, []string{parent.Dest, parent.Dest2}
	task := tm.newTask(parent.Ctx, n)
	task.ID = fmt.Sprintf("%s_%d", parent.ID, index)
	task.PlaylistIndex = index
	task.PlaylistCount = total
	tm.enqueue(task, queue.PriorityLow)
	return task, nil
}

// SetPlaylistTotal changes how many videos the parent waits for, if not all of them could be added.
func (tm *TaskManager) SetPlaylistTotal(parent *Task, total int) {
	parent.Update(func() { parent.PlaylistCount = total })
	tm.updatePlaylist(parent, 0)
}

// updatePlaylist counts finished videos in the parent's PlaylistIndex and completes it after the last one.
func (tm *TaskManager) updatePlaylist(parent *Task, finished int) {
	var done bool
	parent.Update(func() {
		parent.PlaylistIndex += finished
		if parent.PlaylistCount > 0 {
			parent.Progress = float64(parent.PlaylistIndex) / float64(parent.PlaylistCount) * 100
		}
		done = !isTerminalStatus(parent.Status) && parent.PlaylistIndex >= parent.PlaylistCount
	})
	if done {
		parent.SetStatus(StatusCompleted)
	}
}

// playlistItemDone tells the playlist that one of its videos finished, whatever the result.
func (tm *TaskManager) playlistItemDone(task *Task) {
	parentID, _, isItem := strings.Cut(task.ID, "_")
	if !isItem {
		return
	}
	parent := tm.GetTask(parentID)
	var finished bool
	task.Read(func() { finished = isTerminalStatus(task.Status) })
	if parent != nil && finished {
		tm.updatePlaylist(parent, 1)
	}
}

func (t *Task) SaveToDB() error {
	if t.DB == nil {
		return nil
	}

	var record domain.TaskRecord
	t.Read(func() {
		record = domain.TaskRecord{
			ID:             t.ID,
			GID:            t.GID,
			Type:           string(t.Type),
			Status:         string(t.Status),
			URL:            t.URL,
			FileName:       t.FileName,
			LocalPath:      t.LocalPath,
			RemotePath:     t.RemotePath,
			RemoteURL:      t.RemoteURL,
			Dest:           t.Dest,
			Dest2:          t.Dest2,
			TotalSize:      t.TotalSize,
			DownloadedSize: t.DownloadedSize,
			UploadedSize:   t.UploadedSize,
			ChatID:         t.ChatID,
			UserID:         t.UserID,
			CreatedAt:      t.CreatedAt,
			Zip:            t.Zip,
			Unzip:          t.Unzip,
			// Password is deliberately not persisted: it stayed readable in the DB. A recovered
			// archive task that needs one fails extraction and must be resent.
			Error:          t.Error,
			Quality:        t.Quality,
			RetryCount:     t.RetryCount,
			OrigFileName:   t.OrigFileName,
			SubtitleLangs:  t.SubtitleLangs,
			Hardsub:        t.Hardsub,
			MessageID:      t.MessageID,
			ReplyMessageID: t.ReplyMessageID,
			PlaylistIndex:  t.PlaylistIndex,
			PlaylistCount:  t.PlaylistCount,
		}

		if !t.CompletedAt.IsZero() {
			record.CompletedAt = struct {
				Time  time.Time
				Valid bool
			}{Time: t.CompletedAt, Valid: true}
		}
	})

	ctx := context.Background()
	err := t.DB.Save(ctx, record)
	if err != nil {
		slog.Error("Failed to save task to database", "taskID", t.ID, "status", t.Status, "error", err)
	}
	return err
}

func (tm *TaskManager) GetTask(taskID string) *Task {
	tm.Mu.RLock()
	defer tm.Mu.RUnlock()
	return tm.Tasks[taskID]
}

func (tm *TaskManager) GetTaskByGID(gid string) *Task {
	tm.Mu.RLock()
	defer tm.Mu.RUnlock()
	for _, task := range tm.Tasks {
		var match bool
		task.Read(func() { match = gid != "" && task.GID == gid })
		if match {
			return task
		}
	}
	return nil
}

func (tm *TaskManager) GetActiveTasks() []*Task {
	tm.Mu.RLock()
	defer tm.Mu.RUnlock()

	var active []*Task
	for _, task := range tm.Tasks {
		var finished bool
		task.Read(func() { finished = isTerminalStatus(task.Status) })
		if !finished {
			active = append(active, task)
		}
	}

	sort.Slice(active, func(i, j int) bool {
		return active[i].CreatedAt.Before(active[j].CreatedAt)
	})

	return active
}

// CancelTask stops a task, and for a playlist also its videos.
func (tm *TaskManager) CancelTask(taskID string) bool {
	tm.Mu.Lock()
	task, exists := tm.Tasks[taskID]
	if !exists {
		tm.Mu.Unlock()
		return false
	}
	tasks := []*Task{task}
	if task.Type == TypePlaylist {
		for id, item := range tm.Tasks {
			if strings.HasPrefix(id, taskID+"_") {
				tasks = append(tasks, item)
			}
		}
	}
	for _, t := range tasks {
		delete(tm.Tasks, t.ID)
	}
	tm.Mu.Unlock()

	cancelled := false
	for _, t := range tasks {
		if !t.Cancel(StatusCancelled) {
			continue
		}
		cancelled = true
		if tm.CheckpointManager != nil {
			if err := tm.CheckpointManager.DeleteCheckpoint(t.ID); err != nil {
				slog.Warn("Failed to delete checkpoint", "taskID", t.ID, "error", err)
			}
		}
		if tm.OnCancel != nil {
			tm.OnCancel(t)
		}
	}
	return cancelled
}

func (t *Task) Cancel(status TaskStatus) bool {
	var shouldCancel bool
	t.Update(func() {
		if !isTerminalStatus(t.Status) {
			t.Status = status
			t.CompletedAt = time.Now().UTC()
			if t.CancelFunc != nil {
				t.CancelFunc()
			}
			shouldCancel = true
		}
	})

	if !shouldCancel {
		return false
	}

	_ = t.SaveToDB()
	return true
}

func (tm *TaskManager) CancelAllTasks() int {
	tm.Mu.RLock()
	var taskIDs []string
	for id := range tm.Tasks {
		taskIDs = append(taskIDs, id)
	}
	tm.Mu.RUnlock()

	cancelledCount := 0
	for _, id := range taskIDs {
		if tm.CancelTask(id) {
			cancelledCount++
		}
	}
	return cancelledCount
}

func (tm *TaskManager) worker() {
	for {
		select {
		case <-tm.ShutdownChan:
			return
		case <-tm.QueueSignal:
		}
		// Until the queue is empty: signals are dropped while the channel is full.
		for !tm.IsShuttingDown() {
			task, ok := tm.Queue.DequeueNonBlocking().(*Task)
			if !ok {
				break
			}
			tm.Semaphore <- struct{}{} // shared with the items of batches
			tm.runTask(task)
			<-tm.Semaphore
		}
	}
}

// runTask turns a panic into a failed task, so one bad task cannot stop the whole bot.
func (tm *TaskManager) runTask(task *Task) {
	tm.Wg.Add(1)
	defer tm.Wg.Done()
	defer func() {
		if r := recover(); r != nil {
			slog.Error("Task processing panicked", "taskID", task.ID, "panic", r, "stack", string(debug.Stack()))
			task.SetError("Internal error")
		}
	}()
	if tm.ProcessTaskFunc != nil {
		tm.ProcessTaskFunc(task)
	}
}

func (tm *TaskManager) IsShuttingDown() bool {
	select {
	case <-tm.ShutdownChan:
		return true
	default:
		return false
	}
}

func (t *Task) UpdateFromProgressUpdate(up downloader.ProgressUpdate) {
	t.Update(func() {
		if up.FileName != "" {
			t.FileName = up.FileName
		}
		if up.Downloaded != 0 {
			t.DownloadedSize = up.Downloaded
		}
		if up.Total != 0 {
			t.TotalSize = up.Total
		}
		if up.Speed != 0 {
			t.Speed = up.Speed
		}
		t.Progress = up.Progress
		if up.Connections != 0 {
			t.Connections = up.Connections
		}
		if up.ETA != 0 {
			t.ETA = up.ETA
		}
		if up.Error != "" {
			t.Error = up.Error
		}
		if up.Message != "" {
			t.ProcessingMessage = up.Message
			t.Speed = 0
			t.ETA = 0
		}
	})
}

func (t *Task) UpdateFromUploadProgress(up uploader.ProgressUpdate) {
	t.Update(func() {
		if up.UploadedSize > 0 {
			t.UploadedSize = up.UploadedSize
		}
		if up.TotalSize > 0 {
			t.TotalSize = up.TotalSize
		}
		if up.Progress > 0 {
			t.Progress = up.Progress
		}
		if up.Speed > 0 {
			t.Speed = up.Speed
		}
		if up.ETA > 0 {
			t.ETA = up.ETA
		}
		if up.Error != "" {
			t.Error = up.Error
		}
	})
}

func (t *Task) SetProgress(progress float64) {
	t.Update(func() {
		t.Progress = progress
	})
}

func (t *Task) CompleteTelegramUpload(msgID int, uploadedSize int64, fileID string) {
	t.Update(func() {
		t.ResultMessageID = msgID
		t.Progress = 100
		t.UploadedSize = uploadedSize
		t.RemotePath = "telegram"
		t.TelegramFileID = fileID
	})
}

func (t *Task) SetStatus(status TaskStatus) {
	t.Update(func() {
		if t.Status == StatusCancelled && status != StatusCancelled {
			return
		}
		oldStatus := t.Status
		t.Status = status
		if status == StatusDownloading {
			if t.Type == TypeYTDLP || t.Type == TypeMirror || t.Type == TypeLeech || t.Type == TypeTorrent {
				t.Connections = 16
			}
		}
		if isTerminalStatus(status) {
			t.CompletedAt = time.Now().UTC()
			if oldStatus != status {
				metrics.TasksTotal.WithLabelValues(string(t.Type), string(status)).Inc()
			}
		}
	})
	_ = t.SaveToDB()
}

func (t *Task) SetError(err string) {
	t.Update(func() {
		// Cancel wins: a task cancelled mid-flight must not flip to failed
		// when its context tears down, mirroring the SetStatus guard.
		if t.Status == StatusCancelled {
			return
		}
		t.Error = utils.RedactToken(err)
		t.Status = StatusFailed
		t.CompletedAt = time.Now().UTC()
		metrics.TasksTotal.WithLabelValues(string(t.Type), "failed").Inc()
	})
	_ = t.SaveToDB()
}

func (t *Task) GetSnapshot() domain.TaskSnapshot {
	return t.Task.GetSnapshot()
}
