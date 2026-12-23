package service

import (
	"context"
	"database/sql"
	"log/slog"
	"maps"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"
	"zee-mirror/internal/config"
	"zee-mirror/internal/database"
	"zee-mirror/internal/downloader"
	"zee-mirror/internal/queue"
	"zee-mirror/internal/recovery"
	"zee-mirror/internal/repository"
	"zee-mirror/plugins/registry"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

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
	Language             func(userID int64) string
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

// isTerminalStatus is the single seam for terminal-state checks shared by
// Task, BatchTask, and cleanup paths.
func isTerminalStatus(s TaskStatus) bool {
	return s == StatusCompleted || s == StatusFailed || s == StatusCancelled || s == StatusExpired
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
