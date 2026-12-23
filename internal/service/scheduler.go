package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/internal/repository"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

const schedulerPollInterval = 30 * time.Second

// ScheduleTaskType maps a /schedule type to the task type and quality that run it.
// zip and unzip are mirror tasks; their flags are stored with the schedule.
func ScheduleTaskType(kind string) (taskType TaskType, quality string, ok bool) {
	switch kind {
	case "mirror", "zip", "unzip":
		return TypeMirror, "", true
	case "mp3", "audio":
		return TypeYTDLP, "audio", true
	case "video":
		return TypeYTDLP, "", true
	}
	return "", "", false
}

type Scheduler struct {
	repo    repository.TaskRepository
	manager *TaskManager
}

func NewScheduler(repo repository.TaskRepository, manager *TaskManager) *Scheduler {
	return &Scheduler{repo: repo, manager: manager}
}

func (s *Scheduler) Start() {
	go s.run()
}

func (s *Scheduler) run() {
	ticker := time.NewTicker(schedulerPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-s.manager.ShutdownChan:
			return
		case <-ticker.C:
			s.processDue(context.Background())
		}
	}
}

func (s *Scheduler) processDue(ctx context.Context) {
	tasks, err := s.repo.GetPendingScheduled(ctx)
	if err != nil {
		slog.Error("Failed to read the scheduled tasks", "error", err)
		return
	}

	for _, st := range tasks {
		if err := s.executeScheduled(ctx, st); err != nil {
			slog.Error("Failed to start a scheduled task", "error", err, "id", st.ID)
			continue
		}
	}
}

func (s *Scheduler) executeScheduled(ctx context.Context, st domain.ScheduledTask) error {
	// Rows saved before /schedule validated URLs may hold file:// paths; drop them, or they retry forever.
	if !utils.IsValidURL(st.URL) {
		if err := s.repo.DeleteScheduled(ctx, st.ID); err != nil {
			return err
		}
		return fmt.Errorf("%w: scheduled URL rejected", domain.ErrInvalidInput)
	}

	// Claimed before the task exists: a failed write later must not start the download twice.
	if err := s.repo.SetScheduledStatus(ctx, st.ID, "running"); err != nil {
		return err
	}

	taskType, quality, ok := ScheduleTaskType(st.TaskType)
	if !ok {
		return s.fail(ctx, st, fmt.Errorf("%w: unknown schedule type %q", domain.ErrInvalidInput, st.TaskType))
	}

	if quality == "" {
		quality = st.Quality
	}

	task, err := s.manager.CreateTask(NewTask{
		Type: taskType, URL: st.URL, FileName: st.FileName, Quality: quality,
		Zip: st.Zip, Unzip: st.Unzip, Password: st.Password,
		ChatID: st.ChatID, UserID: st.UserID,
	})
	// The per-minute limit clears by itself, so this one is worth another try.
	if errors.Is(err, domain.ErrLimitExceeded) {
		return errors.Join(err, s.repo.SetScheduledStatus(ctx, st.ID, "pending"))
	}
	if err != nil {
		return s.fail(ctx, st, err)
	}

	return s.repo.MarkScheduledDone(ctx, st.ID, task.ID)
}

func (s *Scheduler) fail(ctx context.Context, st domain.ScheduledTask, cause error) error {
	if s.manager.Bot != nil {
		lang := "id"
		if s.manager.Language != nil {
			lang = s.manager.Language(st.UserID)
		}
		msg := tgbotapi.NewMessage(st.ChatID, fmt.Sprintf(i18n.Pick(lang, "Jadwal %s gagal dijalankan: %s\n%s", "The schedule %s could not start: %s\n%s"), st.TaskType, i18n.Error(lang, cause.Error()), st.URL))
		if _, err := s.manager.Bot.Send(msg); err != nil {
			slog.Error("Failed to report a scheduled task", "error", err, "id", st.ID)
		}
	}
	return errors.Join(cause, s.repo.SetScheduledStatus(ctx, st.ID, "failed"))
}
