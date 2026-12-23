package service

import (
	"context"
	"log/slog"
	"time"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/downloader"
	"zee-mirror/internal/metrics"
	"zee-mirror/internal/repository"
	"zee-mirror/internal/uploader"
	"zee-mirror/pkg/utils"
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
	MarkdownV2  = "MarkdownV2"
	UnknownFile = "unknown_file"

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
