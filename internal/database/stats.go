package database

import (
	"context"
	"database/sql"
	"errors"
	"time"
	"zee-mirror/internal/domain"
)

func (db *DB) GetBotStats(ctx context.Context) (map[string]interface{}, error) {
	var total, completed, failed int
	var bandwidth int64
	err := db.QueryRowContext(ctx, `
		SELECT COUNT(*),
			COUNT(CASE WHEN status = 'completed' THEN 1 END),
			COUNT(CASE WHEN status = 'failed' THEN 1 END),
			COALESCE(SUM(CASE WHEN status = 'completed' THEN total_size ELSE 0 END), 0)
		FROM tasks
	`).Scan(&total, &completed, &failed, &bandwidth)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"total_tasks":     total,
		"completed_tasks": completed,
		"failed_tasks":    failed,
		"total_bandwidth": bandwidth,
	}, nil
}

type UserStats = domain.UserStats

func (db *DB) GetUserStats(ctx context.Context, userID int64) (*UserStats, error) {
	stats := &UserStats{UserID: userID}

	err := db.QueryRowContext(ctx, "SELECT COALESCE(username, '') FROM users WHERE id = $1", userID).Scan(&stats.Username)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	err = db.QueryRowContext(ctx, `
		SELECT COUNT(*),
			COUNT(CASE WHEN status = 'completed' THEN 1 END),
			COUNT(CASE WHEN status = 'failed' THEN 1 END),
			COALESCE(SUM(CASE WHEN status = 'completed' THEN total_size ELSE 0 END), 0)
		FROM tasks WHERE user_id = $1
	`, userID).Scan(&stats.TotalDownloads, &stats.SuccessfulTasks, &stats.FailedTasks, &stats.TotalBandwidth)
	if err != nil {
		return nil, err
	}
	err = db.QueryRowContext(ctx, "SELECT created_at FROM tasks WHERE user_id = $1 ORDER BY created_at DESC LIMIT 1", userID).Scan(&stats.LastActive)
	if errors.Is(err, sql.ErrNoRows) {
		stats.LastActive = time.Now()
	} else if err != nil {
		return nil, err
	}
	stats.LastActive = stats.LastActive.Local()
	return stats, nil
}

type DailyStats = domain.DailyStats

// lastDays returns the start of the first and the end of the last of n local days up to today, in UTC
// like created_at.
func lastDays(n int) (start, end string) {
	y, m, d := time.Now().Date()
	const layout = "2006-01-02 15:04:05"
	return time.Date(y, m, d-n+1, 0, 0, 0, 0, time.Local).UTC().Format(layout),
		time.Date(y, m, d+1, 0, 0, 0, 0, time.Local).UTC().Format(layout)
}

func (db *DB) GetTodayStats(ctx context.Context) (*DailyStats, error) {
	days, err := db.dailyStats(ctx, 1)
	if err != nil {
		return nil, err
	}
	return &days[0], nil
}

// GetUserTodayStats also counts the size of running tasks as bandwidth, so the daily limit cannot be
// passed by starting many large tasks at once.
func (db *DB) GetUserTodayStats(ctx context.Context, userID int64) (*DailyStats, error) {
	stats := &DailyStats{Date: time.Now()}
	start, end := lastDays(1)

	err := db.QueryRowContext(ctx, `
		SELECT COUNT(*),
			COUNT(CASE WHEN status = 'completed' THEN 1 END),
			COUNT(CASE WHEN status = 'failed' THEN 1 END),
			COALESCE(SUM(CASE WHEN status NOT IN ('failed', 'cancelled', 'expired') THEN total_size ELSE 0 END), 0)
		FROM tasks WHERE user_id = $1 AND created_at >= $2 AND created_at < $3
	`, userID, start, end).Scan(&stats.TotalTasks, &stats.CompletedTasks, &stats.FailedTasks, &stats.TotalBandwidth)
	if err != nil {
		return nil, err
	}
	return stats, nil
}

func (db *DB) GetWeeklyStats(ctx context.Context) ([]DailyStats, error) {
	return db.dailyStats(ctx, 7)
}

func (db *DB) GetMonthlyStats(ctx context.Context) ([]DailyStats, error) {
	return db.dailyStats(ctx, 30)
}

// dailyStats returns one entry per day, oldest first.
func (db *DB) dailyStats(ctx context.Context, days int) ([]DailyStats, error) {
	start, end := lastDays(days)

	rows, err := db.QueryContext(ctx, `
		SELECT `+db.dayExpr()+` as day,
			COUNT(*) as total,
			COUNT(CASE WHEN status = 'completed' THEN 1 END) as completed,
			COUNT(CASE WHEN status = 'failed' THEN 1 END) as failed,
			COALESCE(SUM(CASE WHEN status = 'completed' THEN total_size ELSE 0 END), 0) as bandwidth
		FROM tasks WHERE created_at >= $1 AND created_at < $2
		GROUP BY 1 ORDER BY day
	`, start, end)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	found := make(map[string]DailyStats)
	for rows.Next() {
		var day string
		var ds DailyStats
		if err := rows.Scan(&day, &ds.TotalTasks, &ds.CompletedTasks, &ds.FailedTasks, &ds.TotalBandwidth); err != nil {
			return nil, err
		}
		found[day] = ds
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	stats := make([]DailyStats, 0, days)
	for i := days - 1; i >= 0; i-- {
		date := time.Now().AddDate(0, 0, -i)
		ds := found[date.Format("2006-01-02")]
		ds.Date = date
		stats = append(stats, ds)
	}
	return stats, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
