package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/queue"
	"zee-mirror/pkg/utils"

	"github.com/google/uuid"
)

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

// isPrivileged routes queue privilege through the Authorizer seam; bare
// managers in tests fall back to the env-based check with identical semantics.
func (tm *TaskManager) isPrivileged(userID int64) bool {
	if tm.Auth != nil {
		return tm.Auth.IsPrivileged(userID)
	}
	return isEnvPrivileged(tm.Config, userID)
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
