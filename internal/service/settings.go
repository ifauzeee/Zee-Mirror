package service

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

type Settings struct {
	DefaultMode        string
	YTDLPQuality       string
	Mu                 sync.RWMutex
	AutoDeleteMessages bool
}

func NewSettings() *Settings {
	return &Settings{
		AutoDeleteMessages: true,
		DefaultMode:        string(TypeMirror),
		YTDLPQuality:       "1080p",
	}
}

// Mode is what the bot does with a magnet link sent without a command.
func (s *Settings) Mode() string {
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	return s.DefaultMode
}

// Quality is the yt-dlp quality used when a command does not name one.
func (s *Settings) Quality() string {
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	return s.YTDLPQuality
}

func (s *BotService) HandleSettings(message *tgbotapi.Message) {
	lang := s.GetUserLanguage(message.From.ID)
	text := s.formatSettingsMessage(message.From.ID)
	keyboard := s.getSettingsKeyboard(lang)

	msg := tgbotapi.NewMessage(message.Chat.ID, text)
	msg.ParseMode = MarkdownV2
	msg.ReplyMarkup = keyboard
	sentMsg, err := s.Send(msg)
	if err == nil {
		s.AutoDeleteMessage(message.Chat.ID, sentMsg.MessageID, 60*time.Second)
	}
}

func (s *BotService) HandleLanguage(message *tgbotapi.Message) {
	lang := s.GetUserLanguage(message.From.ID)
	text := i18n.T(lang, "settings_select_language")
	keyboard := s.getSettingsKeyboard(lang)

	msg := tgbotapi.NewMessage(message.Chat.ID, text)
	msg.ParseMode = MarkdownV2
	msg.ReplyMarkup = keyboard
	msg.ReplyParameters.MessageID = message.MessageID
	_, _ = s.Send(msg)
}

func (s *BotService) HandleSettingsCallback(callback *tgbotapi.CallbackQuery, parts []string) {
	lang := s.GetUserLanguage(callback.From.ID)
	if len(parts) < 2 {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, ""))
		return
	}

	ctx := context.Background()
	action := parts[1]
	// Everything except the language applies to all users.
	if !strings.HasPrefix(action, "lang_") && !s.IsAdmin(callback.From.ID) {
		_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, i18n.Pick(lang, "❌ Hanya Admin", "❌ Admin only")))
		return
	}
	s.Settings.Mu.Lock()
	if val, err := s.DB.Get(ctx, "auto_delete_messages"); err == nil {
		s.Settings.AutoDeleteMessages = (val == "true")
	}
	if val, err := s.DB.Get(ctx, "default_mode"); err == nil {
		s.Settings.DefaultMode = val
	}
	s.Settings.Mu.Unlock()

	answer := ""
	var err error
	switch action {
	case "auto_delete":
		s.Settings.Mu.RLock()
		on := !s.Settings.AutoDeleteMessages
		s.Settings.Mu.RUnlock()
		answer = i18n.Pick(lang, "❌ Hapus otomatis: MATI", "❌ Auto delete: OFF")
		if on {
			answer = i18n.Pick(lang, "✅ Hapus otomatis: AKTIF", "✅ Auto delete: ON")
		}
		err = s.saveSetting(ctx, "auto_delete_messages", strconv.FormatBool(on), func() { s.Settings.AutoDeleteMessages = on })

	case "default_mirror", "default_leech":
		mode := strings.TrimPrefix(action, "default_")
		answer = i18n.Pick(lang, "Bawaan: ", "Default: ") + mode
		err = s.saveSetting(ctx, "default_mode", mode, func() { s.Settings.DefaultMode = mode })

	case "quality_720", "quality_1080", "quality_2160":
		quality := strings.TrimPrefix(action, "quality_") + "p"
		answer = i18n.Pick(lang, "📺 Kualitas: ", "📺 Quality: ") + quality
		err = s.saveSetting(ctx, "ytdlp_quality", quality, func() { s.Settings.YTDLPQuality = quality })

	case "lang_id", "lang_en":
		lang = strings.TrimPrefix(action, "lang_")
		flag, name := languageLabel(lang)
		answer = flag + " " + name
		err = s.DB.SetLanguage(ctx, callback.From.ID, lang)
		if err == nil && s.OnLanguageChange != nil {
			go s.OnLanguageChange(callback.From.ID, lang)
		}
	}
	if err != nil {
		slog.Error("Failed to save a setting", "error", err, "setting", action)
		answer = i18n.Pick(lang, "❌ Gagal menyimpan, coba lagi", "❌ Could not save it, please try again")
	}
	_, _ = s.Bot.Request(tgbotapi.NewCallback(callback.ID, answer))

	text := s.formatSettingsMessage(callback.From.ID)
	keyboard := s.getSettingsKeyboard(lang)

	editMsg := tgbotapi.NewEditMessageText(callback.Message.Chat.ID, callback.Message.MessageID, text)
	editMsg.ParseMode = MarkdownV2
	editMsg.ReplyMarkup = &keyboard
	_, _ = s.Send(editMsg)
}

// saveSetting applies a setting only once it is stored, so that a restart does not undo it.
func (s *BotService) saveSetting(ctx context.Context, key, value string, apply func()) error {
	if err := s.DB.Set(ctx, key, value); err != nil {
		return err
	}
	s.Settings.Mu.Lock()
	defer s.Settings.Mu.Unlock()
	apply()
	return nil
}

func languageLabel(lang string) (flag, name string) {
	if lang == "en" {
		return "🇺🇸", "English"
	}
	return "🇮🇩", "Indonesia"
}

func (s *BotService) formatSettingsMessage(userID int64) string {
	s.Settings.Mu.RLock()
	defer s.Settings.Mu.RUnlock()

	lang := s.GetUserLanguage(userID)

	autoDeleteStatus := i18n.Pick(lang, "❌ MATI", "❌ OFF")
	if s.Settings.AutoDeleteMessages {
		autoDeleteStatus = i18n.Pick(lang, "✅ AKTIF", "✅ ON")
	}

	defaultModeEmoji := "📥"
	if s.Settings.DefaultMode == ModeLeech {
		defaultModeEmoji = "🔗"
	}

	langFlag, langName := languageLabel(lang)

	cookiesStatus := i18n.T(lang, "settings_cookies_missing")
	if _, err := os.Stat(filepath.Join(s.Config.ConfigDir, "cookies.txt")); err == nil {
		cookiesStatus = i18n.T(lang, "settings_cookies_installed")
	}

	return fmt.Sprintf("⚙️ *%s*\n\n"+
		"*%s:* %s\n"+
		"_%s_\n\n"+
		"*%s:* %s %s\n"+
		"_%s_\n\n"+
		"*%s:* 📺 %s\n"+
		"_%s_\n\n"+
		"*%s:* %s\n"+
		"_%s_\n\n"+
		"*%s:* %s %s\n\n"+
		"%s",
		i18n.T(lang, "settings_title"),
		i18n.T(lang, "settings_auto_delete"), autoDeleteStatus,
		i18n.T(lang, "settings_auto_delete_desc"),
		i18n.T(lang, "settings_default_mode"), defaultModeEmoji, utils.EscapeMarkdownV2(s.Settings.DefaultMode),
		i18n.T(lang, "settings_default_mode_desc"),
		i18n.T(lang, "settings_ytdlp_quality"), utils.EscapeMarkdownV2(s.Settings.YTDLPQuality),
		i18n.T(lang, "settings_ytdlp_quality_desc"),
		i18n.T(lang, "settings_cookies"), cookiesStatus,
		i18n.T(lang, "settings_cookies_desc"),
		i18n.T(lang, "settings_language"), langFlag, langName,
		i18n.T(lang, "settings_footer"),
	)
}

func (s *BotService) getSettingsKeyboard(lang string) tgbotapi.InlineKeyboardMarkup {
	s.Settings.Mu.RLock()
	autoDelete, mode, quality := s.Settings.AutoDeleteMessages, s.Settings.DefaultMode, s.Settings.YTDLPQuality
	s.Settings.Mu.RUnlock()

	mark := func(on bool, label string) string {
		if on {
			return "✅ " + label
		}
		return label
	}
	btn := tgbotapi.NewInlineKeyboardButtonData
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(btn(mark(autoDelete, i18n.Pick(lang, "Hapus Otomatis", "Auto Delete")), "settings:auto_delete")),
		tgbotapi.NewInlineKeyboardRow(
			btn(mark(mode == string(TypeMirror), "Mirror"), "settings:default_mirror"),
			btn(mark(mode == string(TypeLeech), "Leech"), "settings:default_leech")),
		tgbotapi.NewInlineKeyboardRow(
			btn(mark(quality == "720p", "720p"), "settings:quality_720"),
			btn(mark(quality == "1080p", "1080p"), "settings:quality_1080"),
			btn(mark(quality == "2160p", "4K"), "settings:quality_2160")),
		tgbotapi.NewInlineKeyboardRow(
			btn("Indonesia", "settings:lang_id"), btn("English", "settings:lang_en")),
	)
}
