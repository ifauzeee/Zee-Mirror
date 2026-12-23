package admin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

const (
	UnknownSize = "unknown"
)

func HandleAuth(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if message.From.ID != s.Config.OwnerID {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "AKSES DITOLAK", "ACCESS DENIED"), i18n.Pick(lang, "Hanya Owner yang bisa menggunakan perintah ini\\.", "Only the Owner can use this command\\.")))
		return
	}

	targetID, username := parseUserArgs(message, args)
	if targetID == 0 {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "FORMAT SALAH", "INVALID FORMAT"), i18n.Pick(lang, "Gunakan: `/authorize ID [nama]` atau reply ke user\\.", "Usage: `/authorize ID [name]`, or reply to a user\\.")))
		return
	}

	if username == "" || username == UnknownSize {
		username = "User"
	}

	ctx := context.Background()
	user, err := s.DB.GetByID(ctx, targetID)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		user = &domain.User{
			ID:                targetID,
			Username:          username,
			Role:              service.RoleAuthorized,
			CreatedAt:         time.Now(),
			MaxDailyTasks:     s.Config.DefaultMaxDailyTasks,
			MaxDailyBandwidth: s.Config.DefaultMaxDailyBandwidth,
		}
		err = s.DB.Upsert(ctx, *user)
	case err == nil && user.Role != "user":
		s.Reply(message, service.GetSuccessMessage(i18n.Pick(lang, "AKSES DIBERIKAN", "ACCESS GRANTED"), fmt.Sprintf(i18n.Pick(lang, "Pengguna `%d` sudah punya akses sebagai `%s`\\.", "User `%d` already has access as `%s`\\."), targetID, strings.ToUpper(user.Role))))
		return
	case err == nil: // keeps the limits and the expiry date
		username = user.Username
		err = s.DB.SetRole(ctx, targetID, service.RoleAuthorized)
	}
	if err != nil {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "KESALAHAN DATABASE", "DATABASE ERROR"), utils.EscapeMarkdownV2(fmt.Sprintf(i18n.Pick(lang, "Gagal menyimpan user: %v", "Could not save the user: %v"), err))))
		return
	}

	quota := i18n.Pick(lang, "Tanpa batas", "Unlimited")
	if user.MaxDailyTasks != -1 || user.MaxDailyBandwidth != -1 {
		tasks := i18n.Pick(lang, "Tanpa batas", "Unlimited")
		if user.MaxDailyTasks != -1 {
			tasks = fmt.Sprintf("%d", user.MaxDailyTasks)
		}
		bw := i18n.Pick(lang, "Tanpa batas", "Unlimited")
		if user.MaxDailyBandwidth != -1 {
			bw = utils.FormatBytes(user.MaxDailyBandwidth)
		}
		quota = fmt.Sprintf(i18n.Pick(lang, "Task: %s | Bandwidth: %s", "Tasks: %s | Bandwidth: %s"), tasks, bw)
	}

	content := fmt.Sprintf(i18n.Pick(lang, "👤 *User:* %s\n🏷️ *ID:* `%d`\n🔰 *Role:* `Authorized`\n♾️ *Kuota:* `%s`", "👤 *User:* %s\n🏷️ *ID:* `%d`\n🔰 *Role:* `Authorized`\n♾️ *Limits:* `%s`"),
		utils.EscapeMarkdownV2(username), targetID, utils.EscapeMarkdownV2(quota))
	s.Reply(message, service.GetSuccessMessage(i18n.Pick(lang, "AKSES DIBERIKAN", "ACCESS GRANTED"), content))
}

func HandleUnauth(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if message.From.ID != s.Config.OwnerID {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "AKSES DITOLAK", "ACCESS DENIED"), i18n.Pick(lang, "Hanya Owner yang bisa menggunakan perintah ini\\.", "Only the Owner can use this command\\.")))
		return
	}

	if args == "" {
		s.Reply(message, i18n.Pick(lang, "⚠️ *Format Salah*\n\nGunakan: `/unauthorize <user_id>`", "⚠️ *Wrong Format*\n\nUsage: `/unauthorize <user_id>`"))
		return
	}

	userID, err := strconv.ParseInt(args, 10, 64)
	if err != nil {
		s.Reply(message, i18n.Pick(lang, "⚠️ *ID User Tidak Valid*", "⚠️ *Invalid User ID*"))
		return
	}
	if s.IsOwner(userID) {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "KESALAHAN", "ERROR"), i18n.Pick(lang, "Akses Owner tidak bisa dicabut\\.", "The Owner always has access\\.")))
		return
	}
	if slices.Contains(s.Config.AuthorizedUsers, userID) {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "KESALAHAN", "ERROR"), fmt.Sprintf(i18n.Pick(lang, "User `%d` diberi akses lewat AUTHORIZED\\_USERS\\. Hapus dari file \\.env lalu restart bot\\.", "User `%d` has access through AUTHORIZED\\_USERS\\. Remove them from the \\.env file and restart the bot\\."), userID)))
		return
	}

	ctx := context.Background()
	if err := s.DB.SetRole(ctx, userID, "user"); err != nil {
		s.Reply(message, fmt.Sprintf(i18n.Pick(lang, "❌ *Gagal menghapus user:* %s", "❌ *Could not remove the user:* %s"), utils.EscapeMarkdownV2(err.Error())))
		return
	}

	s.Reply(message, fmt.Sprintf(i18n.Pick(lang, "✅ *Akses user %d sudah dicabut*", "✅ *User %d no longer has access*"), userID))
}

func HandleUserList(s *service.BotService, message *tgbotapi.Message) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAdmin(message.From.ID) {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "AKSES DITOLAK", "ACCESS DENIED"), i18n.Pick(lang, "Hanya Admin/Owner yang bisa menggunakan perintah ini\\.", "Only an Admin or the Owner can use this command\\.")))
		return
	}

	ctx := context.Background()
	usersCount, _ := s.DB.GetCount(ctx)
	users, err := s.DB.GetAll(ctx)
	if err != nil {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "KESALAHAN DATABASE", "DATABASE ERROR"), i18n.Pick(lang, "Gagal mengambil daftar user\\.", "Could not load the users\\.")))
		return
	}

	var content strings.Builder
	_, _ = fmt.Fprintf(&content, i18n.Pick(lang, "Total Pengguna: %d\n\n", "Total users: %d\n\n"), usersCount)
	for _, u := range users {
		status := "✅"
		if !u.IsActive {
			status = "❌"
		}

		role := u.Role

		limits := ""
		if u.MaxDailyTasks != -1 {
			limits += fmt.Sprintf("T:%d ", u.MaxDailyTasks)
		}
		if u.MaxDailyBandwidth != -1 {
			limits += fmt.Sprintf("B:%s ", utils.FormatBytes(u.MaxDailyBandwidth))
		}
		if limits == "" {
			limits = "♾️"
		}

		_, _ = fmt.Fprintf(&content, "%s `%d` \\| %s \\(*%s*\\) \\[%s\\]\n",
			status, u.ID, utils.EscapeMarkdownV2(u.Username), strings.ToUpper(role), utils.EscapeMarkdownV2(limits))
	}

	s.Reply(message, service.ProfessionalMessage(i18n.Pick(lang, "DAFTAR PENGGUNA", "USERS"), content.String()))
}

func RemoveUserHandler(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAdmin(message.From.ID) {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "AKSES DITOLAK", "ACCESS DENIED"), i18n.Pick(lang, "Hanya Admin/Owner yang bisa menggunakan perintah ini\\.", "Only an Admin or the Owner can use this command\\.")))
		return
	}

	targetID, _ := parseUserArgs(message, args)
	if targetID == 0 {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "FORMAT SALAH", "INVALID FORMAT"), i18n.Pick(lang, "Gunakan: `/removeuser ID` atau reply ke user\\.", "Usage: `/removeuser ID`, or reply to a user\\.")))
		return
	}

	if s.IsOwner(targetID) {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "KESALAHAN", "ERROR"), i18n.Pick(lang, "Tidak bisa menghapus Owner\\.", "The Owner cannot be removed\\.")))
		return
	}
	if denyAdminChange(s, message, targetID, "") {
		return
	}

	ctx := context.Background()
	err := s.DB.Delete(ctx, targetID)
	if err != nil {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "KESALAHAN DATABASE", "DATABASE ERROR"), fmt.Sprintf(i18n.Pick(lang, "Gagal menghapus user: %v", "Could not remove the user: %v"), err)))
		return
	}

	s.Reply(message, service.GetSuccessMessage(i18n.Pick(lang, "PENGGUNA DIHAPUS", "USER REMOVED"), fmt.Sprintf(i18n.Pick(lang, "Pengguna `%d` telah dihapus dari database\\.", "User `%d` was removed from the database\\."), targetID)))
}

// denyAdminChange stops an admin from adding, demoting or removing admins; only the owner may.
func denyAdminChange(s *service.BotService, message *tgbotapi.Message, targetID int64, newRole string) bool {
	lang := s.GetUserLanguage(message.From.ID)
	if s.IsOwner(message.From.ID) || (newRole != service.RoleAdmin && !s.IsAdmin(targetID)) {
		return false
	}
	s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "AKSES DITOLAK", "ACCESS DENIED"), i18n.Pick(lang, "Hanya Owner yang bisa mengubah Admin\\.", "Only the Owner can change an Admin\\.")))
	return true
}

func SetRoleHandler(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAdmin(message.From.ID) {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "AKSES DITOLAK", "ACCESS DENIED"), i18n.Pick(lang, "Hanya Admin/Owner yang bisa menggunakan perintah ini\\.", "Only an Admin or the Owner can use this command\\.")))
		return
	}

	targetID, _ := parseUserArgs(message, args)
	if targetID == 0 {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "FORMAT SALAH", "INVALID FORMAT"), i18n.Pick(lang, "Gunakan: `/setrole ID <role>` atau reply ke user dengan `<role>`\\.", "Usage: `/setrole ID <role>`, or reply to a user with `<role>`\\.")))
		return
	}

	if s.IsOwner(targetID) {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "KESALAHAN", "ERROR"), i18n.Pick(lang, "Role Owner tidak bisa diubah\\.", "The role of the Owner cannot be changed\\.")))
		return
	}

	parts := strings.Fields(args)
	role := "authorized"
	if len(parts) > 1 {
		role = parts[1]
	} else if message.ReplyToMessage != nil && len(parts) > 0 {
		role = parts[0]
	}

	role = strings.ToLower(role)
	if !slices.Contains([]string{service.RoleAdmin, service.RoleAuthorized, "user"}, role) {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "ROLE TIDAK VALID", "INVALID ROLE"), i18n.Pick(lang, "Pilihan role: `admin`, `authorized`, atau `user`", "Roles: `admin`, `authorized` or `user`")))
		return
	}
	if denyAdminChange(s, message, targetID, role) {
		return
	}

	ctx := context.Background()
	err := s.DB.SetRole(ctx, targetID, role)
	if err != nil {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "KESALAHAN DATABASE", "DATABASE ERROR"), fmt.Sprintf(i18n.Pick(lang, "Gagal mengubah role: %v", "Could not change the role: %v"), err)))
		return
	}

	s.Reply(message, service.GetSuccessMessage(i18n.Pick(lang, "ROLE DIPERBARUI", "ROLE UPDATED"), fmt.Sprintf(i18n.Pick(lang, "Role pengguna `%d` telah diubah menjadi `%s`\\.", "The role of user `%d` is now `%s`\\."), targetID, strings.ToUpper(role))))
}

func SetLimitHandler(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAdmin(message.From.ID) {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "AKSES DITOLAK", "ACCESS DENIED"), i18n.Pick(lang, "Hanya Admin/Owner yang bisa menggunakan perintah ini\\.", "Only an Admin or the Owner can use this command\\.")))
		return
	}

	targetID, _ := parseUserArgs(message, args)
	if targetID == 0 {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "FORMAT SALAH", "INVALID FORMAT"), i18n.Pick(lang, "Gunakan: `/setlimit ID <task> <bandwidth>` atau reply dengan `<task> <bandwidth>`\\.\nGunakan \\-1 untuk tanpa batas\\.", "Usage: `/setlimit ID <tasks> <bandwidth>`, or reply with `<tasks> <bandwidth>`\\.\nUse \\-1 for no limit\\.")))
		return
	}

	parts := strings.Fields(args)
	remainingArgs := parts
	if len(parts) > 0 {
		var maybeID int64
		_, err := fmt.Sscanf(parts[0], "%d", &maybeID)
		if err == nil && maybeID == targetID {
			remainingArgs = parts[1:]
		}
	}

	if len(remainingArgs) < 2 {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "FORMAT SALAH", "INVALID FORMAT"), i18n.Pick(lang, "Berikan jumlah task dan bandwidth \\(misal: 10 50GB\\)\\.", "Give a number of tasks and a bandwidth \\(for example: 10 50GB\\)\\.")))
		return
	}

	maxTasks, err := strconv.Atoi(remainingArgs[0])
	if err != nil || (maxTasks <= 0 && maxTasks != -1) {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "NILAI TIDAK VALID", "INVALID VALUE"), i18n.Pick(lang, "Jumlah task harus lebih dari 0, atau \\-1 untuk tanpa batas\\.", "The number of tasks must be more than 0, or \\-1 for no limit\\.")))
		return
	}

	maxBandwidth := utils.ParseBytesString(remainingArgs[1])
	if remainingArgs[1] == "-1" {
		maxBandwidth = -1
	}
	if maxBandwidth <= 0 && maxBandwidth != -1 {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "NILAI TIDAK VALID", "INVALID VALUE"), i18n.Pick(lang, "Bandwidth harus lebih dari 0 \\(misal: 10GB, 100MB\\), atau \\-1 untuk tanpa batas\\.", "The bandwidth must be more than 0 \\(for example: 10GB, 100MB\\), or \\-1 for no limit\\.")))
		return
	}

	ctx := context.Background()
	err = s.DB.SetLimits(ctx, targetID, maxTasks, maxBandwidth)
	if err != nil {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "KESALAHAN DATABASE", "DATABASE ERROR"), fmt.Sprintf(i18n.Pick(lang, "Gagal menyimpan limit: %v", "Could not save the limits: %v"), err)))
		return
	}

	bwStr := i18n.Pick(lang, "Tanpa batas", "Unlimited")
	if maxBandwidth != -1 {
		bwStr = utils.FormatBytes(maxBandwidth)
	}
	taskStr := i18n.Pick(lang, "Tanpa batas", "Unlimited")
	if maxTasks != -1 {
		taskStr = strconv.Itoa(maxTasks)
	}

	content := fmt.Sprintf(i18n.Pick(lang, "👤 *ID User:* `%d`\n📋 *Task Harian:* `%s`\n📊 *Bandwidth Harian:* `%s`", "👤 *User ID:* `%d`\n📋 *Daily Tasks:* `%s`\n📊 *Daily Bandwidth:* `%s`"),
		targetID, taskStr, bwStr)
	s.Reply(message, service.GetSuccessMessage(i18n.Pick(lang, "BATAS DIPERBARUI", "LIMITS UPDATED"), content))
}

func SetExpireHandler(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAdmin(message.From.ID) {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "AKSES DITOLAK", "ACCESS DENIED"), i18n.Pick(lang, "Hanya Admin/Owner yang bisa menggunakan perintah ini\\.", "Only an Admin or the Owner can use this command\\.")))
		return
	}

	targetID, _ := parseUserArgs(message, args)
	if targetID == 0 {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "FORMAT SALAH", "INVALID FORMAT"), i18n.Pick(lang, "Gunakan: `/setexpire ID <hari>` atau reply dengan `<hari>`\\.", "Usage: `/setexpire ID <days>`, or reply with `<days>`\\.")))
		return
	}
	if denyAdminChange(s, message, targetID, "") {
		return
	}

	parts := strings.Fields(args)
	remainingArgs := parts
	if len(parts) > 0 {
		var maybeID int64
		_, err := fmt.Sscanf(parts[0], "%d", &maybeID)
		if err == nil && maybeID == targetID {
			remainingArgs = parts[1:]
		}
	}

	if len(remainingArgs) < 1 {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "FORMAT SALAH", "INVALID FORMAT"), i18n.Pick(lang, "Berikan jumlah hari masa aktif\\.", "Give the number of days\\.")))
		return
	}

	days, err := strconv.Atoi(remainingArgs[0])
	if err != nil || (days <= 0 && days != -1) {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "NILAI TIDAK VALID", "INVALID VALUE"), i18n.Pick(lang, "Jumlah hari harus lebih dari 0, atau \\-1 untuk tanpa batas\\.", "The number of days must be more than 0, or \\-1 for no limit\\.")))
		return
	}

	var expiresAt time.Time // zero means no expiry
	if days != -1 {
		expiresAt = time.Now().AddDate(0, 0, days)
	}
	ctx := context.Background()
	err = s.DB.SetExpiration(ctx, targetID, expiresAt)
	if err != nil {
		s.Reply(message, service.GetErrorMessage(i18n.Pick(lang, "KESALAHAN DATABASE", "DATABASE ERROR"), fmt.Sprintf(i18n.Pick(lang, "Gagal menyimpan masa aktif: %v", "Could not save the expiry date: %v"), err)))
		return
	}

	if days == -1 {
		s.Reply(message, service.GetSuccessMessage(i18n.Pick(lang, "MASA AKTIF DIPERBARUI", "EXPIRATION UPDATED"), fmt.Sprintf(i18n.Pick(lang, "Masa aktif pengguna `%d` sekarang tanpa batas\\.", "The access of user `%d` no longer expires\\."), targetID)))
		return
	}
	s.Reply(message, service.GetSuccessMessage(i18n.Pick(lang, "MASA AKTIF DIPERBARUI", "EXPIRATION UPDATED"), fmt.Sprintf(i18n.Pick(lang, "Masa aktif pengguna `%d` diperbarui hingga *%s* \\(%d hari\\)\\.", "User `%d` has access until *%s* \\(%d days\\)\\."),
		targetID, expiresAt.Format("02 Jan 2006"), days)))
}

func parseUserArgs(message *tgbotapi.Message, args string) (int64, string) {
	if message.ReplyToMessage != nil {
		username := message.ReplyToMessage.From.UserName
		if username == "" {
			username = message.ReplyToMessage.From.FirstName
		}
		return message.ReplyToMessage.From.ID, username
	}

	if args != "" {
		parts := strings.Fields(args)
		if len(parts) > 0 {
			var id int64
			_, err := fmt.Sscanf(parts[0], "%d", &id)
			if err != nil {
				return 0, ""
			}
			username := UnknownSize
			if len(parts) > 1 {
				username = parts[1]
			}
			return id, username
		}
	}

	return 0, ""
}
