package database

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"
	"zee-mirror/internal/domain"
)

type TaskRecord = domain.TaskRecord

// Columns that can be NULL need COALESCE: scanning NULL fails, and the row would be skipped.
const taskColumns = "id, COALESCE(gid, ''), type, status, COALESCE(url, ''), COALESCE(file_name, ''), COALESCE(local_path, ''), COALESCE(remote_path, ''), COALESCE(remote_url, ''), " +
	"COALESCE(total_size, 0), COALESCE(downloaded_size, 0), COALESCE(uploaded_size, 0), chat_id, user_id, created_at, completed_at, COALESCE(zip, FALSE), COALESCE(unzip, FALSE), " +
	"COALESCE(password, ''), COALESCE(error, ''), COALESCE(retries, 0), COALESCE(quality, ''), notify_url, orig_file_name, subtitle_langs, hardsub, dest, dest2, message_id, reply_message_id, playlist_index, playlist_count"

// scanTask reads one taskColumns row; scan is the Scan method of a row or rows.
func scanTask(scan func(dest ...any) error) (*TaskRecord, error) {
	t := &TaskRecord{}
	err := scan(
		&t.ID, &t.GID, &t.Type, &t.Status, &t.URL, &t.FileName, &t.LocalPath, &t.RemotePath, &t.RemoteURL,
		&t.TotalSize, &t.DownloadedSize, &t.UploadedSize, &t.ChatID, &t.UserID, &t.CreatedAt,
		&t.CompletedAt, &t.Zip, &t.Unzip, &t.Password, &t.Error, &t.RetryCount, &t.Quality, &t.NotifyURL,
		&t.OrigFileName, &t.SubtitleLangs, &t.Hardsub, &t.Dest, &t.Dest2, &t.MessageID, &t.ReplyMessageID,
		&t.PlaylistIndex, &t.PlaylistCount,
	)
	return t, err
}

func (db *DB) GetCompletedTaskByURL(ctx context.Context, url, quality string) (*TaskRecord, error) {
	tr, err := scanTask(db.QueryRowContext(ctx, `
		SELECT `+taskColumns+` FROM tasks WHERE url = $1 AND COALESCE(quality, '') = $2 AND status = 'completed'
		ORDER BY created_at DESC LIMIT 1
	`, url, quality).Scan)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return tr, nil
}

func (db *DB) Save(ctx context.Context, t TaskRecord) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO tasks (
			id, gid, type, status, url, file_name, local_path, remote_path, remote_url,
			total_size, downloaded_size, uploaded_size, chat_id, user_id, created_at,
			completed_at, zip, unzip, password, error, retries, quality, notify_url,
			orig_file_name, subtitle_langs, hardsub, dest, dest2, message_id, reply_message_id,
			playlist_index, playlist_count
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23,
			$24, $25, $26, $27, $28, $29, $30, $31, $32)
		ON CONFLICT(id) DO UPDATE SET
			gid = excluded.gid,
			status = excluded.status,
			file_name = excluded.file_name,
			local_path = excluded.local_path,
			remote_path = excluded.remote_path,
			remote_url = excluded.remote_url,
			total_size = excluded.total_size,
			downloaded_size = excluded.downloaded_size,
			uploaded_size = excluded.uploaded_size,
			completed_at = excluded.completed_at,
			error = excluded.error,
			retries = excluded.retries,
			quality = excluded.quality,
			dest = excluded.dest,
			dest2 = excluded.dest2
	`, t.ID, t.GID, t.Type, t.Status, t.URL, t.FileName, t.LocalPath, t.RemotePath, t.RemoteURL,
		t.TotalSize, t.DownloadedSize, t.UploadedSize, t.ChatID, t.UserID, t.CreatedAt,
		t.CompletedAt, t.Zip, t.Unzip, t.Password, t.Error, t.RetryCount, t.Quality, t.NotifyURL,
		t.OrigFileName, t.SubtitleLangs, t.Hardsub, t.Dest, t.Dest2, t.MessageID, t.ReplyMessageID,
		t.PlaylistIndex, t.PlaylistCount)
	return err
}

func (db *DB) GetActive(ctx context.Context) ([]TaskRecord, error) {
	rows, err := db.QueryContext(ctx, "SELECT "+taskColumns+" FROM tasks WHERE status NOT IN ('completed', 'failed', 'cancelled', 'expired')")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var tasks []TaskRecord
	for rows.Next() {
		t, err := scanTask(rows.Scan)
		if err != nil {
			slog.Error("Error scanning task", "error", err)
			continue
		}
		tasks = append(tasks, *t)
	}
	return tasks, rows.Err()
}

func (db *DB) GetTaskByID(ctx context.Context, id string) (*TaskRecord, error) {
	tr, err := scanTask(db.QueryRowContext(ctx, `
		SELECT `+taskColumns+` FROM tasks WHERE id = $1
	`, id).Scan)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return tr, nil
}

func (db *DB) UpdateStatus(ctx context.Context, taskID, status, errorMsg string) error {
	_, err := db.ExecContext(ctx, "UPDATE tasks SET status = $1, error = $2 WHERE id = $3", status, errorMsg, taskID)
	return err
}

func (db *DB) SetNotifyURLByUser(ctx context.Context, userID int64, url string) error {
	_, err := db.ExecContext(ctx, "UPDATE tasks SET notify_url=$1 WHERE user_id=$2 AND status NOT IN ('completed','failed','cancelled','expired')", url, userID)
	return err
}

func (db *DB) DeleteOld(ctx context.Context, before string) (int, error) {
	result, err := db.ExecContext(ctx, "DELETE FROM tasks WHERE status IN ('completed', 'failed', 'cancelled', 'expired') AND created_at < $1", before)
	if err != nil {
		return 0, err
	}
	affected, _ := result.RowsAffected()

	// Same retention for the audit trail, otherwise it grows forever. The count returned is tasks only.
	if _, err := db.ExecContext(ctx, "DELETE FROM audit_logs WHERE created_at < $1", before); err != nil {
		slog.Warn("Failed to prune audit logs", "error", err)
	}
	return int(affected), nil
}

func (db *DB) GetRecentLogs(ctx context.Context, limit int) ([]map[string]interface{}, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, type, status, COALESCE(file_name, ''), created_at, COALESCE(error, '')
		FROM tasks 
		ORDER BY created_at DESC 
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var logs []map[string]interface{}
	for rows.Next() {
		var id, taskType, status, fileName, errorStr string
		var createdAt time.Time
		if err := rows.Scan(&id, &taskType, &status, &fileName, &createdAt, &errorStr); err != nil {
			continue
		}

		level := "info"
		message := fmt.Sprintf("[%s] %s - %s", taskType, fileName, status)
		switch status {
		case "failed":
			level = "error"
			message = fmt.Sprintf("[%s] %s - %s: %s", taskType, fileName, status, errorStr)
		case "completed":
			level = "success"
		}

		logs = append(logs, map[string]interface{}{
			"level":     level,
			"message":   message,
			"timestamp": createdAt,
		})
	}
	return logs, rows.Err()
}
