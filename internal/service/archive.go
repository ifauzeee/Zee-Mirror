package service

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"zee-mirror/internal/domain"
	"zee-mirror/pkg/utils"
)

func (s *BotService) extractArchive(task *Task) error {
	task.SetStatus(StatusExtracting)
	s.updateTaskStatus(task)

	var originalFilename string
	if task.OrigFileName != "" {
		originalFilename = strings.TrimSuffix(task.OrigFileName, filepath.Ext(task.OrigFileName))
	} else {
		originalFilename = strings.TrimSuffix(task.FileName, filepath.Ext(task.FileName))
	}

	extractDir := filepath.Join(filepath.Dir(task.LocalPath), originalFilename)

	if err := os.MkdirAll(extractDir, 0750); err != nil {
		return fmt.Errorf("%w: failed to create extract directory: %v", domain.ErrStorage, err)
	}

	args := []string{
		"x",
		task.LocalPath,
		"-o" + extractDir,
		"-y",
	}

	if task.Password != "" {
		args = append(args, "-p"+task.Password)
	}

	ctx, cancel := context.WithCancel(task.Ctx)
	defer cancel()

	cmd := execCommand(ctx, "7z", args...)

	output, err := cmd.CombinedOutput()

	if task.Status == StatusCancelled {
		return fmt.Errorf("%w", domain.ErrTaskCancelled)
	}

	if err != nil {
		return fmt.Errorf("%w: 7zz extract failed: %v, output: %s", domain.ErrExternal, err, string(output))
	}

	task.LocalPath = extractDir
	task.FileName = filepath.Base(extractDir)

	totalSize, err := utils.CalculateDirSize(extractDir)
	if err != nil {
		slog.Warn("Could not calculate directory size during extract", "error", err, "path", extractDir)
	} else {
		task.Update(func() {
			task.TotalSize = totalSize
			task.DownloadedSize = totalSize
			task.Progress = 100
		})
	}

	return nil
}

func (s *BotService) createZipArchive(task *Task) error {
	task.SetStatus(StatusZipping)
	s.updateTaskStatus(task)

	var zipName string
	if task.OrigFileName != "" {
		zipName = task.OrigFileName + ".zip"
	} else {
		zipName = task.FileName + ".zip"
	}

	// Own folder: a half-written zip next to the download would be picked up as the download on resume.
	zipDir := filepath.Join(filepath.Dir(task.LocalPath), "_zip")
	if err := os.MkdirAll(zipDir, 0750); err != nil {
		return fmt.Errorf("%w: failed to create zip directory: %v", domain.ErrStorage, err)
	}
	zipPath := filepath.Join(zipDir, zipName)

	args := []string{
		"a",
		"-tzip",
		zipPath,
		task.LocalPath,
		"-y",
	}

	if task.Password != "" {
		args = append(args, "-p"+task.Password)
		args = append(args, "-mhe=on")
	}

	ctx, cancel := context.WithCancel(task.Ctx)
	defer cancel()

	cmd := execCommand(ctx, "7z", args...)

	output, err := cmd.CombinedOutput()

	if task.Status == StatusCancelled {
		return fmt.Errorf("%w", domain.ErrTaskCancelled)
	}

	if err != nil {
		return fmt.Errorf("%w: 7zz zip failed: %v, output: %s", domain.ErrExternal, err, string(output))
	}

	task.LocalPath = zipPath
	task.FileName = filepath.Base(zipPath)

	return nil
}

// interrupted reports whether a shutdown, not the user or an error, stopped the task.
// Such a task keeps its status and files, and the next start resumes it.
func (s *BotService) interrupted(task *Task) bool {
	var done bool
	task.Read(func() {
		done = isTerminalStatus(task.Status)
	})
	return !done && s.TaskManager.IsShuttingDown()
}

func (s *BotService) failTask(task *Task, msg string) {
	if s.interrupted(task) {
		return
	}
	task.SetError(msg)
	s.updateTaskStatus(task)
}

func (s *BotService) cleanupTask(task *Task) {
	if s.interrupted(task) {
		return
	}

	if s.TaskManager.CheckpointManager != nil {
		if err := s.TaskManager.CheckpointManager.DeleteCheckpoint(task.ID); err != nil {
			slog.Warn("Failed to delete checkpoint", "taskID", task.ID, "error", err)
		}
	}

	taskDir := filepath.Join(s.TaskManager.DownloadDir, task.ID)
	_ = os.RemoveAll(taskDir)
}
