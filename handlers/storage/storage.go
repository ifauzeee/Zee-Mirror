package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"time"

	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

type Provider struct {
	Name       string
	RemoteName string
	Type       string
	Icon       string
}

func GetAvailableStorages(s *service.BotService) ([]Provider, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	configPath := s.TaskManager.ConfigDir + "/rclone.conf"

	cmd := exec.CommandContext(ctx, "rclone", "listremotes", "--config", configPath, "--long")
	output, err := cmd.Output()

	if err != nil {
		return nil, fmt.Errorf("failed to list remotes: %w", err)
	}

	var providers []Provider
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")

	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) >= 2 {
			name := strings.TrimSuffix(parts[0], ":")
			remoteType := parts[1]

			provider := Provider{
				Name:       name,
				RemoteName: parts[0],
				Type:       remoteType,
				Icon:       getStorageIcon(remoteType),
			}
			providers = append(providers, provider)
		}
	}

	return providers, nil
}

func getStorageIcon(storageType string) string {
	switch strings.ToLower(storageType) {
	case "drive":
		return "📁"
	case "onedrive":
		return "☁️"
	case "dropbox":
		return "📦"
	case "mega":
		return "🔷"
	case "s3", "b2":
		return "🪣"
	case "ftp", "sftp":
		return "🖥️"
	case "webdav":
		return "🌐"
	default:
		return "💾"
	}
}

func HandleStorages(s *service.BotService, message *tgbotapi.Message) {
	if !s.IsAuthorized(message.From.ID) {
		return
	}
	ShowStorages(s, message, 0)
}

// ShowStorages lists the storages in a new message, or in an existing one if messageID is set.
func ShowStorages(s *service.BotService, message *tgbotapi.Message, messageID int) {
	lang := s.GetUserLanguage(message.From.ID)
	menu := tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Menu", "dashboard:back"),
		tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Tutup", "Close"), "storage:close"))

	providers, err := GetAvailableStorages(s)
	if err != nil {
		s.SendOrEditMessage(message.Chat.ID, messageID, fmt.Sprintf(i18n.Pick(lang, "❌ *Gagal mendapatkan daftar storage*\n\n%s", "❌ *Could not list the storages*\n\n%s"), utils.EscapeMarkdownV2(err.Error())), tgbotapi.NewInlineKeyboardMarkup(menu))
		return
	}

	if len(providers) == 0 {
		s.SendOrEditMessage(message.Chat.ID, messageID, i18n.Pick(lang, "📭 *Belum ada storage*\n\nTambahkan remote di rclone\\.conf", "📭 *No storage is set up*\n\nAdd a remote to rclone\\.conf"), tgbotapi.NewInlineKeyboardMarkup(menu))
		return
	}

	var text strings.Builder
	text.WriteString(i18n.Pick(lang, "💾 *Storage yang Tersedia*\n", "💾 *Available Storages*\n"))
	text.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━\n\n")

	var rows [][]tgbotapi.InlineKeyboardButton
	for _, p := range providers {
		fmt.Fprintf(&text, "%s *%s* \\(%s\\)\n", p.Icon, utils.EscapeMarkdownV2(p.Name), utils.EscapeMarkdownV2(p.Type))
		if data := "storage:select:" + p.Name; len(data) <= 64 { // limit of Telegram
			rows = append(rows, tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonData(p.Name, data)))
		}
	}

	text.WriteString("\n━━━━━━━━━━━━━━━━━━━━━━━━\n")
	text.WriteString(i18n.Pick(lang, "*Dipakai:* `", "*In use:* `") + utils.EscapeMarkdownV2Code(s.Config.Dest()) + "`")

	s.SendOrEditMessage(message.Chat.ID, messageID, text.String(), tgbotapi.NewInlineKeyboardMarkup(append(rows, menu)...))
}

func HandleStorageCallback(s *service.BotService, callback *tgbotapi.CallbackQuery, parts []string) {
	lang := s.GetUserLanguage(callback.From.ID)
	answer := ""
	defer func() { _, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, answer)) }()
	if len(parts) < 2 {
		return
	}

	storageName := ""
	if len(parts) > 2 {
		storageName = parts[2]
	}

	switch parts[1] {
	case "list":
		ShowStorages(s, &tgbotapi.Message{Chat: callback.Message.Chat, From: callback.From}, callback.Message.MessageID)
	case "select":
		text := fmt.Sprintf(i18n.Pick(lang, "💾 *Storage: %s*\n\nPilih aksi:", "💾 *Storage: %s*\n\nChoose an action:"), utils.EscapeMarkdownV2(storageName))
		showStoragePage(s, callback, text,
			tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Lihat isi", "Browse"), "storage:browse:"+storageName),
			tgbotapi.NewInlineKeyboardButtonData("Info", "storage:info:"+storageName))
	case "browse":
		// The root holds everything in the account, not only files of the bot.
		if !s.IsAdmin(callback.From.ID) {
			answer = i18n.Pick(lang, "❌ Hanya Admin", "❌ Admin only")
			return
		}
		handleStorageBrowse(s, callback, storageName)
	case "info":
		handleStorageInfo(s, callback, storageName)
	case service.CmdClose:
		_, _ = s.Bot.Request(tgbotapi.NewDeleteMessage(callback.Message.Chat.ID, callback.Message.MessageID))
	}
}

func showStoragePage(s *service.BotService, callback *tgbotapi.CallbackQuery, text string, buttons ...tgbotapi.InlineKeyboardButton) {
	lang := s.GetUserLanguage(callback.From.ID)
	back := tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Kembali", "Back"), "storage:list"),
		tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Tutup", "Close"), "storage:close"))
	kb := tgbotapi.NewInlineKeyboardMarkup(back)
	if len(buttons) > 0 {
		kb = tgbotapi.NewInlineKeyboardMarkup(buttons, back)
	}
	s.EditMessageWithMarkup(callback.Message.Chat.ID, callback.Message.MessageID, text, &kb)
}

func handleStorageBrowse(s *service.BotService, callback *tgbotapi.CallbackQuery, storageName string) {
	lang := s.GetUserLanguage(callback.From.ID)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	configPath := s.TaskManager.ConfigDir + "/rclone.conf"
	output, err := exec.CommandContext(ctx, "rclone", "lsjson", storageName+":", "--config", configPath).Output()
	var files []service.DriveFile
	if err == nil {
		err = json.Unmarshal(output, &files)
	}
	if err != nil {
		showStoragePage(s, callback, fmt.Sprintf(i18n.Pick(lang, "❌ *Gagal membuka storage*\n\n%s", "❌ *Could not open the storage*\n\n%s"), utils.EscapeMarkdownV2(err.Error())))
		return
	}

	var text strings.Builder
	fmt.Fprintf(&text, "📂 *%s*\n", utils.EscapeMarkdownV2(storageName+":"))
	text.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━\n\n")

	for i, f := range files {
		if i >= 15 {
			fmt.Fprintf(&text, i18n.Pick(lang, "\n_\\.\\.\\. dan %d item lainnya_", "\n_\\.\\.\\. and %d more_"), len(files)-15)
			break
		}
		icon := "📄"
		if f.IsDir {
			icon = "📁"
		}
		fmt.Fprintf(&text, "%s `%s`\n", icon, utils.EscapeMarkdownV2Code(utils.TruncateString(f.Name, 40)))
	}
	showStoragePage(s, callback, text.String())
}

func handleStorageInfo(s *service.BotService, callback *tgbotapi.CallbackQuery, storageName string) {
	lang := s.GetUserLanguage(callback.From.ID)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	configPath := s.TaskManager.ConfigDir + "/rclone.conf"
	output, err := exec.CommandContext(ctx, "rclone", "about", storageName+":", "--config", configPath, "--json").Output()

	var text strings.Builder
	fmt.Fprintf(&text, i18n.Pick(lang, "ℹ️ *Info Storage: %s*\n", "ℹ️ *Storage Info: %s*\n"), utils.EscapeMarkdownV2(storageName))
	text.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━\n\n")

	var info struct{ Total, Used, Free *int64 } // not every storage reports all three
	if err != nil || json.Unmarshal(output, &info) != nil {
		text.WriteString(i18n.Pick(lang, "_Info tidak tersedia_\n", "_No info available_\n"))
	}
	for _, line := range []struct {
		value *int64
		label string
	}{{info.Total, "📊 *Total:*"}, {info.Used, i18n.Pick(lang, "💾 *Terpakai:*", "💾 *Used:*")}, {info.Free, i18n.Pick(lang, "✅ *Kosong:*", "✅ *Free:*")}} {
		if line.value != nil {
			fmt.Fprintf(&text, "%s `%s`\n", line.label, utils.EscapeMarkdownV2Code(utils.FormatBytes(*line.value)))
		}
	}
	showStoragePage(s, callback, text.String())
}

func HandleSetStorage(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAdmin(message.From.ID) {
		s.Reply(message, i18n.Pick(lang, "❌ *Akses Ditolak*", "❌ *Access Denied*"))
		return
	}

	// Without ":" rclone treats the name as a folder on this server.
	remoteName, _, ok := strings.Cut(args, ":")
	if !ok {
		s.Reply(message, i18n.Pick(lang, "⚠️ *Format Salah*\n\nGunakan: `/setstorage remote:/path`\n\nContoh: `/setstorage gdrive:/MyMirror`", "⚠️ *Wrong Format*\n\nUsage: `/setstorage remote:/path`\n\nExample: `/setstorage gdrive:/MyMirror`"))
		return
	}

	providers, err := GetAvailableStorages(s)
	if err != nil {
		s.Reply(message, i18n.Pick(lang, "❌ *Gagal memeriksa storage*", "❌ *Could not check the storage*"))
		return
	}

	found := false
	for _, p := range providers {
		if p.Name == remoteName {
			found = true
			break
		}
	}

	if !found {
		s.Reply(message, fmt.Sprintf(i18n.Pick(lang, "❌ *Remote tidak ditemukan:* `%s`", "❌ *Remote not found:* `%s`"), utils.EscapeMarkdownV2(remoteName)))
		return
	}

	if err := s.DB.Set(context.Background(), "rclone_dest", args); err != nil {
		slog.Error("Failed to save the storage", "error", err)
		s.Reply(message, i18n.Pick(lang, "❌ *Gagal menyimpan storage\\.* Coba lagi\\.", "❌ *Could not save the storage\\.* Please try again\\."))
		return
	}
	s.Config.SetDest(args)

	s.Reply(message, fmt.Sprintf(i18n.Pick(lang, "✅ *Storage Diperbarui*\n\n📂 Tujuan: `%s`", "✅ *Storage Updated*\n\n📂 Destination: `%s`"), utils.EscapeMarkdownV2Code(args)))
}
