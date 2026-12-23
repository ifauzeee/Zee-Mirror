package queue

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestRateLimit_SurvivesRestart(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE rate_limits (user_id INTEGER PRIMARY KEY, tokens REAL NOT NULL, last_fetch REAL NOT NULL, updated_at DATETIME)`); err != nil {
		t.Fatal(err)
	}

	before := NewUserRateLimiterWithDB(1, 2, db)
	before.Allow(1)
	before.Allow(1)
	before.Persist()

	if NewUserRateLimiterWithDB(1, 2, db).Allow(1) {
		t.Error("a restart must not refill the limit")
	}
}
