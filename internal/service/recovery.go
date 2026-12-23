package service

import (
	"context"

	"zee-mirror/internal/domain"
	"zee-mirror/internal/repository"
)

// taskFromRecord rebuilds a task after a restart. A field missing here is silently lost.
func taskFromRecord(r domain.TaskRecord, db repository.TaskRepository, maxRetries int) *Task {
	ctx, cancel := context.WithCancel(context.Background())

	return &Task{
		Task: domain.Task{
			ID:             r.ID,
			GID:            r.GID,
			Type:           domain.TaskType(r.Type),
			Status:         domain.TaskStatus(r.Status),
			URL:            r.URL,
			FileName:       r.FileName,
			OrigFileName:   r.OrigFileName,
			LocalPath:      r.LocalPath,
			RemotePath:     r.RemotePath,
			RemoteURL:      r.RemoteURL,
			Dest:           r.Dest,
			Dest2:          r.Dest2,
			TotalSize:      r.TotalSize,
			DownloadedSize: r.DownloadedSize,
			UploadedSize:   r.UploadedSize,
			ChatID:         r.ChatID,
			MessageID:      r.MessageID,
			ReplyMessageID: r.ReplyMessageID,
			UserID:         r.UserID,
			CreatedAt:      r.CreatedAt,
			CompletedAt:    r.CompletedAt.Time,
			Zip:            r.Zip,
			Unzip:          r.Unzip,
			Quality:        r.Quality,
			SubtitleLangs:  r.SubtitleLangs,
			Hardsub:        r.Hardsub,
			Password:       r.Password,
			NotifyURL:      r.NotifyURL,
			PlaylistIndex:  r.PlaylistIndex,
			PlaylistCount:  r.PlaylistCount,
			Error:          r.Error,
			Ctx:            ctx,
			CancelFunc:     cancel,
			RetryCount:     r.RetryCount,
			MaxRetries:     maxRetries,
		},
		DB: db,
	}
}
