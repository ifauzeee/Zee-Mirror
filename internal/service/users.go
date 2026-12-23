package service

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"zee-mirror/internal/domain"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

const appliedAuthorizedUsersKey = "applied_authorized_users"

// seedUsers grants access to IDs newly added to AUTHORIZED_USERS. IDs applied on an
// earlier start are skipped, so changes made through the bot survive a restart.
func (s *BotService) seedUsers(ctx context.Context) {
	if err := s.grantRole(ctx, s.Config.OwnerID, "Owner", RoleOwner, -1, -1); err != nil {
		slog.Error("Failed to seed owner", "error", err)
	}

	applied, err := s.DB.Get(ctx, appliedAuthorizedUsersKey)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Error("Failed to load applied authorized users, skipping seed", "error", err)
		return
	}
	known := strings.Split(applied, ",")

	var done []string
	for _, id := range s.Config.AuthorizedUsers {
		idStr := strconv.FormatInt(id, 10)
		if !slices.Contains(known, idStr) && id != s.Config.OwnerID {
			if err := s.grantRole(ctx, id, "Authorized User", RoleAuthorized, s.Config.DefaultMaxDailyTasks, s.Config.DefaultMaxDailyBandwidth); err != nil {
				slog.Error("Failed to seed authorized user", "error", err, "userID", id)
				continue
			}
		}
		done = append(done, idStr)
	}

	if list := strings.Join(done, ","); list != applied {
		if err := s.DB.Set(ctx, appliedAuthorizedUsersKey, list); err != nil {
			slog.Error("Failed to save applied authorized users", "error", err)
		}
	}
}

func (s *BotService) grantRole(ctx context.Context, id int64, username, role string, maxTasks int, maxBandwidth int64) error {
	existing, err := s.DB.GetByID(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return s.DB.Upsert(ctx, domain.User{
			ID:                id,
			Username:          username,
			Role:              role,
			Language:          "id",
			CreatedAt:         time.Now(),
			MaxDailyTasks:     maxTasks,
			MaxDailyBandwidth: maxBandwidth,
			IsActive:          true,
		})
	}
	if err != nil {
		return err
	}
	if existing.Role == role || (role == RoleAuthorized && existing.Role == RoleAdmin) {
		return nil
	}
	return s.DB.SetRole(ctx, id, role)
}

// GetUserLanguage returns "en" or "id". Users may still have a language stored that the bot no longer has.
func (s *BotService) GetUserLanguage(userID int64) string {
	user, err := s.DB.GetByID(context.Background(), userID)
	if err != nil || user.Language != "en" {
		return "id"
	}
	return "en"
}

func (s *BotService) SyncUser(user *tgbotapi.User) {
	if user == nil {
		return
	}

	ctx := context.Background()
	existing, err := s.DB.GetByID(ctx, user.ID)
	if err == nil && existing != nil {
		if existing.Username != user.UserName {
			existing.Username = user.UserName
			if err = s.DB.Upsert(ctx, *existing); err != nil {
				slog.Error("Failed to save the new username", "error", err, "userID", user.ID)
			}
		}
		return
	}
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		slog.Error("Failed to load user, not overwriting it", "error", err, "userID", user.ID)
		return
	}

	role := "user"
	if s.Auth.IsPrivileged(user.ID) {
		if user.ID == s.Config.OwnerID {
			role = "owner"
		} else {
			role = "authorized"
		}
	}

	err = s.DB.Upsert(ctx, domain.User{
		ID:                user.ID,
		Username:          user.UserName,
		Role:              role,
		Language:          "id",
		CreatedAt:         time.Now(),
		MaxDailyTasks:     s.Config.DefaultMaxDailyTasks,
		MaxDailyBandwidth: s.Config.DefaultMaxDailyBandwidth,
		IsActive:          true,
	})
	if err != nil {
		slog.Error("Failed to save the new user", "error", err, "userID", user.ID)
	}
}
