package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/stretchr/testify/require"

	"zee-mirror/internal/config"
	"zee-mirror/internal/database"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/service"
)

func newRolesService(t *testing.T) (*service.BotService, *database.DB) {
	t.Helper()
	db, err := database.NewDB("sqlite", t.TempDir(), "", "../../migrations")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	for id, role := range map[int64]string{2: "admin", 3: "admin", 4: "authorized"} {
		require.NoError(t, db.Upsert(ctx, domain.User{ID: id, Username: "u", Role: role}))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"message_id":1,"chat":{"id":1}}}`))
	}))
	t.Cleanup(srv.Close)
	bot, err := tgbotapi.NewBotAPIWithOptions("1:x", tgbotapi.WithAPIEndpoint(srv.URL+"/bot%s/%s"), tgbotapi.WithHTTPClient(srv.Client()))
	require.NoError(t, err)
	cfg := &config.Config{OwnerID: 1, DefaultMaxDailyTasks: -1, DefaultMaxDailyBandwidth: -1}
	return &service.BotService{Config: cfg, Bot: bot, DB: db, Auth: service.NewAuthService(cfg, db, db)}, db
}

func from(id int64) *tgbotapi.Message { return &tgbotapi.Message{From: &tgbotapi.User{ID: id}} }

func TestAuthorize_KeepsWhatWasSet(t *testing.T) {
	s, db := newRolesService(t)
	ctx := context.Background()
	SetExpireHandler(s, from(1), "4 30")
	SetLimitHandler(s, from(1), "4 5 10GB")
	for _, bad := range []string{"4 -7 10GB", "4 0 10GB", "4 5 0", "4 5 abc"} {
		SetLimitHandler(s, from(1), bad)
	}
	SetExpireHandler(s, from(1), "4 -5")
	HandleUnauth(s, from(1), "4")
	HandleAuth(s, from(1), "4")
	HandleAuth(s, from(1), "3")
	u, err := db.GetByID(ctx, 4)
	require.NoError(t, err)
	require.Equal(t, "authorized", u.Role)
	require.Equal(t, 5, u.MaxDailyTasks)
	require.True(t, u.ExpiresAt.Valid && u.ExpiresAt.Time.After(time.Now()))
	SetExpireHandler(s, from(1), "4 -1")
	u, err = db.GetByID(ctx, 4)
	require.NoError(t, err)
	require.False(t, u.ExpiresAt.Valid)
	u, err = db.GetByID(ctx, 3)
	require.NoError(t, err)
	require.Equal(t, "admin", u.Role, "/authorize must not demote an admin")

	HandleAuth(s, from(1), "9 new")
	u, err = db.GetByID(ctx, 9)
	require.NoError(t, err)
	require.Equal(t, "authorized", u.Role)
	require.Equal(t, -1, u.MaxDailyTasks)
}

func TestRoles_OnlyOwnerChangesAdmins(t *testing.T) {
	s, db := newRolesService(t)
	ctx := context.Background()
	role := func(id int64) string {
		u, getErr := db.GetByID(ctx, id)
		require.NoError(t, getErr)
		return u.Role
	}

	SetRoleHandler(s, from(2), "3 user")
	RemoveUserHandler(s, from(2), "3")
	SetExpireHandler(s, from(2), "3 1")
	u, err := db.GetByID(ctx, 3)
	require.NoError(t, err)
	require.False(t, u.ExpiresAt.Valid)
	require.Equal(t, "admin", role(3), "an admin cannot demote or remove another admin")
	SetRoleHandler(s, from(2), "4 admin")
	SetRoleHandler(s, from(1), "4 owner")
	SetRoleHandler(s, from(1), "4 authorizd")
	require.Equal(t, "authorized", role(4))
	SetRoleHandler(s, from(2), "4 user")
	require.Equal(t, "user", role(4))
	SetRoleHandler(s, from(1), "4 Admin")
	require.Equal(t, "admin", role(4))
}
