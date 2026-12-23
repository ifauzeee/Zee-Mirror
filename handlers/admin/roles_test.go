package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/stretchr/testify/require"

	"zee-mirror/internal/config"
	"zee-mirror/internal/database"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/service"
)

func TestRoles_OnlyOwnerChangesAdmins(t *testing.T) {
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
	bot, err := tgbotapi.NewBotAPIWithClient("1:x", srv.URL+"/bot%s/%s", srv.Client())
	require.NoError(t, err)
	cfg := &config.Config{OwnerID: 1}
	s := &service.BotService{Config: cfg, Bot: bot, DB: db, Auth: service.NewAuthService(cfg, db, db)}

	from := func(id int64) *tgbotapi.Message { return &tgbotapi.Message{From: &tgbotapi.User{ID: id}} }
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
