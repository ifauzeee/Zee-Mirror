package service

import (
	"context"
	"database/sql"
	"testing"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/stretchr/testify/require"

	"zee-mirror/internal/config"
	"zee-mirror/internal/database"
	"zee-mirror/internal/domain"
)

func TestSyncUser_KeepsRoleLimitsAndExpiry(t *testing.T) {
	db, err := database.NewDB("sqlite", t.TempDir(), "", "../../migrations")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	cfg := &config.Config{OwnerID: 1, DefaultMaxDailyTasks: -1, DefaultMaxDailyBandwidth: -1}
	s := &BotService{DB: db, Config: cfg, Auth: NewAuthService(cfg, db, db)}
	ctx := context.Background()

	add := func(id int64, role string, expires sql.NullTime) {
		require.NoError(t, db.Upsert(ctx, domain.User{
			ID: id, Username: "old", Role: role, Language: "en", CreatedAt: time.Now(),
			MaxDailyTasks: 7, MaxDailyBandwidth: 99, ExpiresAt: expires,
		}))
	}
	add(10, RoleAdmin, sql.NullTime{})
	add(11, RoleAuthorized, sql.NullTime{Time: time.Now().Add(-time.Hour), Valid: true})

	for _, id := range []int64{10, 11, 12} {
		s.SyncUser(&tgbotapi.User{ID: id, UserName: "new"})
	}

	require.True(t, s.IsAdmin(10), "admin must stay admin")
	require.False(t, s.IsAuthorized(11), "expired user must stay locked out")
	require.False(t, s.IsAuthorized(12), "unknown user must not gain access")

	admin, err := db.GetByID(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, "new", admin.Username)
	require.Equal(t, "en", admin.Language)
	require.Equal(t, 7, admin.MaxDailyTasks)
	require.EqualValues(t, 99, admin.MaxDailyBandwidth)
}

func TestSeedUsers_RestartKeepsChanges(t *testing.T) {
	db, err := database.NewDB("sqlite", t.TempDir(), "", "../../migrations")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	start := func(ids ...int64) *BotService {
		cfg := &config.Config{OwnerID: 1, AuthorizedUsers: ids, DefaultMaxDailyTasks: -1, DefaultMaxDailyBandwidth: -1}
		s := &BotService{DB: db, Config: cfg, Auth: NewAuthService(cfg, db, db)}
		s.seedUsers(ctx)
		return s
	}

	s := start(10, 11, 12)
	require.True(t, s.IsAuthorized(10))

	require.NoError(t, db.SetLanguage(ctx, 1, "en"))
	require.NoError(t, db.SetRole(ctx, 10, RoleAdmin))
	require.NoError(t, db.SetLimits(ctx, 10, 7, 99))
	require.NoError(t, db.SetExpiration(ctx, 11, time.Now().Add(-time.Hour)))
	require.NoError(t, db.SetRole(ctx, 12, "user"))
	s.SyncUser(&tgbotapi.User{ID: 13, UserName: "new"})

	s = start(10, 11, 12, 13)
	require.True(t, s.IsAdmin(10), "admin must stay admin")
	require.False(t, s.IsAuthorized(11), "expired user must stay locked out")
	require.False(t, s.IsAuthorized(12), "/unauthorize must survive a restart")
	require.True(t, s.IsAuthorized(13), "a known user newly added to the list must gain access")
	require.Equal(t, "en", s.GetUserLanguage(1))
	admin, err := db.GetByID(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 7, admin.MaxDailyTasks)
	require.EqualValues(t, 99, admin.MaxDailyBandwidth)

	start(10, 11, 13)
	require.True(t, start(10, 11, 12, 13).IsAuthorized(12), "removing and re-adding an ID grants access again")
}
