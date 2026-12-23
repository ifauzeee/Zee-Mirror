package database

import (
	"context"
	"database/sql"
	"time"
	"zee-mirror/internal/domain"
)

func (db *DB) GetByID(ctx context.Context, id int64) (*domain.User, error) {
	u := &domain.User{ID: id}
	var expiresAt sql.NullTime

	err := db.QueryRowContext(ctx, `
		SELECT COALESCE(username, ''), role, COALESCE(language, 'id'), COALESCE(max_daily_tasks, -1), COALESCE(max_daily_bandwidth, -1), expires_at, created_at 
		FROM users WHERE id = $1
	`, id).Scan(&u.Username, &u.Role, &u.Language, &u.MaxDailyTasks, &u.MaxDailyBandwidth, &expiresAt, &u.CreatedAt)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	u.ExpiresAt = expiresAt

	u.IsActive = true
	if u.ExpiresAt.Valid && u.ExpiresAt.Time.Before(time.Now()) {
		u.IsActive = false
	}

	return u, nil
}

func (db *DB) Upsert(ctx context.Context, u domain.User) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO users (id, username, role, language, created_at, max_daily_tasks, max_daily_bandwidth, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT(id) DO UPDATE SET
			username = excluded.username,
			role = CASE WHEN users.role = 'owner' THEN 'owner' ELSE excluded.role END,
			language = excluded.language,
			max_daily_tasks = excluded.max_daily_tasks,
			max_daily_bandwidth = excluded.max_daily_bandwidth,
			expires_at = excluded.expires_at
	`, u.ID, u.Username, u.Role, u.Language, u.CreatedAt, u.MaxDailyTasks, u.MaxDailyBandwidth, u.ExpiresAt)
	return err
}

func (db *DB) SetRole(ctx context.Context, id int64, role string) error {
	_, err := db.ExecContext(ctx, "UPDATE users SET role = $1 WHERE id = $2", role, id)
	return err
}

func (db *DB) SetLimits(ctx context.Context, id int64, maxTasks int, maxBandwidth int64) error {
	_, err := db.ExecContext(ctx, "UPDATE users SET max_daily_tasks = $1, max_daily_bandwidth = $2 WHERE id = $3", maxTasks, maxBandwidth, id)
	return err
}

// SetExpiration sets when the access of a user ends. The zero time means never.
func (db *DB) SetExpiration(ctx context.Context, id int64, expiresAt time.Time) error {
	_, err := db.ExecContext(ctx, "UPDATE users SET expires_at = $1 WHERE id = $2", sql.NullTime{Time: expiresAt, Valid: !expiresAt.IsZero()}, id)
	return err
}

func (db *DB) SetLanguage(ctx context.Context, id int64, lang string) error {
	_, err := db.ExecContext(ctx, "UPDATE users SET language = $1 WHERE id = $2", lang, id)
	return err
}

func (db *DB) GetAll(ctx context.Context) ([]domain.User, error) {
	rows, err := db.QueryContext(ctx, "SELECT id, COALESCE(username, ''), role, COALESCE(language, 'id'), COALESCE(max_daily_tasks, -1), COALESCE(max_daily_bandwidth, -1), expires_at, created_at, COALESCE(api_key, '') FROM users")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var users []domain.User
	for rows.Next() {
		var u domain.User
		var expiresAt sql.NullTime
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &u.Language, &u.MaxDailyTasks, &u.MaxDailyBandwidth, &expiresAt, &u.CreatedAt, &u.APIKey); err != nil {
			return nil, err
		}
		u.ExpiresAt = expiresAt
		u.IsActive = true
		if u.ExpiresAt.Valid && u.ExpiresAt.Time.Before(time.Now()) {
			u.IsActive = false
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (db *DB) GetCount(ctx context.Context) (int, error) {
	var count int
	err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&count)
	return count, err
}

// Delete also drops what the user had scheduled, which would still run otherwise.
func (db *DB) Delete(ctx context.Context, id int64) error {
	if _, err := db.ExecContext(ctx, "DELETE FROM scheduled_tasks WHERE user_id = $1 AND status = 'pending'", id); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, "DELETE FROM users WHERE id = $1", id)
	return err
}
