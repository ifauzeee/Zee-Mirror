package service

import (
	"testing"

	"zee-mirror/internal/domain"
)

// A task made from the web API has ChatID 0. It must never reach Telegram:
// the zero BotService has no Bot, so any send attempt would panic.
func TestUpdateTaskStatus_NoChatSendsNothing(_ *testing.T) {
	s := &BotService{}
	for _, st := range []TaskStatus{StatusDownloading, StatusCompleted, StatusFailed} {
		task := &Task{Task: domain.Task{ID: "x", ChatID: 0, Status: st}}
		s.updateTaskStatus(task)
	}
}
