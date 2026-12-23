package service

import (
	"context"
	"fmt"
	"io/fs"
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
		return fmt.Errorf("%w: failed to create extract directory: %w", domain.ErrStorage, err)
	}

	err := s.withDiskSpace(task.Ctx, func(ctx context.Context, _ context.CancelCauseFunc) error {
		return run7z(ctx, task.Password, "x", task.LocalPath, "-o"+extractDir, "-y")
	})
	if task.IsCancelled() {
		return domain.ErrTaskCancelled
	}
	if err != nil {
		return err
	}

	if err = removeSymlinks(extractDir); err != nil {
		return fmt.Errorf("%w: failed to check extracted files: %w", domain.ErrStorage, err)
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

// removeSymlinks deletes links an archive brought along: one could point at a file of the bot, which would
// then be uploaded.
func removeSymlinks(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type()&fs.ModeSymlink != 0 {
			return root.Remove(path)
		}
		return err
	})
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
		return fmt.Errorf("%w: failed to create zip directory: %w", domain.ErrStorage, err)
	}
	zipPath := filepath.Join(zipDir, zipName)

	err := s.withDiskSpace(task.Ctx, func(ctx context.Context, _ context.CancelCauseFunc) error {
		return zipWithPassword(ctx, task.Password, zipPath, task.LocalPath)
	})
	if task.IsCancelled() {
		return domain.ErrTaskCancelled
	}
	if err != nil {
		return err
	}

	task.LocalPath = zipPath
	task.FileName = filepath.Base(zipPath)

	return nil
}

func zipWithPassword(ctx context.Context, password, zipPath string, args ...string) error {
	args = append([]string{"a", "-tzip", "-y", zipPath}, args...)
	if password != "" {
		args = append(args, "-mem=AES256")
	}
	return run7z(ctx, password, args...)
}

func run7z(ctx context.Context, password string, args ...string) error {
	if password != "" {
		args = append(args, "-p") // ask for it: other programs can read the arguments
	}
	cmd := execCommand(ctx, "7z", args...)
	if password != "" {
		cmd.Stdin = strings.NewReader(password + "\n" + password + "\n")
	}
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: 7z failed: %w, output: %s", domain.ErrExternal, err, output)
	}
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

	taskDir := filepath.Join(s.TaskManager.DownloadDir, task.ID)
	_ = os.RemoveAll(taskDir)
}
