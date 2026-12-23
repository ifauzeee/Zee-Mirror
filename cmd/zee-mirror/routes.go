package main

import (
	"context"
	"log/slog"
	"strings"
	"zee-mirror/handlers/admin"
	"zee-mirror/handlers/basic"
	"zee-mirror/handlers/download"
	"zee-mirror/handlers/file"
	"zee-mirror/handlers/media"
	"zee-mirror/handlers/search"
	"zee-mirror/handlers/storage"
	"zee-mirror/internal/router"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

func setupRoutes(r *router.Router) {
	setupBasicRoutes(r)
	setupDownloadRoutes(r)
	setupAdminRoutes(r)
	setupFileManagerRoutes(r)
	setupMediaRoutes(r)
	setupCallbackRoutes(r)

	var helpCommands []basic.HelpCommandEntry
	for _, cmd := range r.GetAllCommandsFlat() {
		helpCommands = append(helpCommands, basic.HelpCommandEntry{
			Name:        cmd.Name,
			Aliases:     cmd.Aliases,
			Description: cmd.Description,
			Category:    cmd.Category,
			Emoji:       cmd.Emoji,
			Detail:      cmd.DetailedFn,
		})
	}
	basic.SetRegisteredCommands(helpCommands)
}

// registerBotMenu pushes the router's command list into Telegram's native command menu, so users get
// autocomplete without BotFather setup. Without a chat it is the menu of everyone who did not choose a language.
func registerBotMenu(bot *tgbotapi.BotAPI, r *router.Router, lang string, chatID int64) {
	var cmds []tgbotapi.BotCommand
	for _, c := range r.GetAllCommandsFlat() {
		if c.Category == "admin" {
			continue
		}
		cmds = append(cmds, tgbotapi.BotCommand{Command: c.Name, Description: c.Description.In(lang)})
	}
	menu := tgbotapi.NewSetMyCommands(cmds[:min(100, len(cmds))]...)
	if chatID != 0 {
		scope := tgbotapi.NewBotCommandScopeChat(chatID)
		menu.Scope = &scope
	}
	if _, err := bot.Request(menu); err != nil {
		slog.Warn("Failed to register Telegram command menu", "error", err)
	}
}

// registerMenus also gives every user who chose English their own menu.
func registerMenus(s *service.BotService, r *router.Router) {
	registerBotMenu(s.Bot, r, "id", 0)
	users, err := s.DB.GetAll(context.Background())
	if err != nil {
		slog.Warn("Failed to load the users for the command menu", "error", err)
	}
	for _, u := range users {
		if u.Language == "en" {
			registerBotMenu(s.Bot, r, "en", u.ID)
		}
	}
}

func setupBasicRoutes(r *router.Router) {
	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "start", Description: i18n.Text{Indonesian: "Pesan sambutan", English: "Welcome message"},
		Category: "general", Emoji: "🤖",
	}, func(s *service.BotService, m *tgbotapi.Message) { basic.StartHandler(s, m) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "help", Description: i18n.Text{Indonesian: "Tampilkan menu bantuan", English: "Show help menu"},
		Category: "general", Emoji: "❓",
	}, func(s *service.BotService, m *tgbotapi.Message) { basic.HelpHandler(s, m) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "settings", Description: i18n.Text{Indonesian: "Menu pengaturan bot", English: "Bot settings menu"},
		Category: "general", Emoji: "⚙️",
		DetailedFn: basic.GetHelpSettings,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		s.HandleSettings(m)
	})

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "ping", Description: i18n.Text{Indonesian: "Cek waktu respons bot", English: "Check bot latency"},
		Category: "monitor", Emoji: "🏓",
		DetailedFn: basic.GetHelpPing,
	}, func(s *service.BotService, m *tgbotapi.Message) { basic.HandlePing(s, m) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "speed", Description: i18n.Text{Indonesian: "Tes kecepatan internet", English: "Internet speedtest"},
		Category: "monitor", Emoji: "🚀",
		DetailedFn: basic.GetHelpSpeed,
	}, func(s *service.BotService, m *tgbotapi.Message) { basic.HandleSpeed(s, m) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "stats", Description: i18n.Text{Indonesian: "Statistik pemakaian bot", English: "Bot usage statistics"},
		Category: "monitor", Emoji: "📈",
		DetailedFn: basic.GetHelpStats,
	}, func(s *service.BotService, m *tgbotapi.Message) { basic.HandleStats(s, m) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "lang", Aliases: []string{"language"},
		Description: i18n.Text{Indonesian: "Pilih bahasa", English: "Set language preference"},
		Category:    "general", Emoji: "🌐",
		DetailedFn: basic.GetHelpLang,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		s.HandleLanguage(m)
	})

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "schedule", Description: i18n.Text{Indonesian: "Jadwalkan task", English: "Schedule a task"},
		Category: "general", Emoji: "📅",
		DetailedFn: basic.GetHelpSchedule,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		basic.HandleSchedule(s, m, m.CommandArguments())
	})
}

func setupDownloadRoutes(r *router.Router) {
	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "mirror", Aliases: []string{"m"},
		Description: i18n.Text{Indonesian: "Upload file dari URL ke Google Drive", English: "Upload a file from a URL to Google Drive"},
		Category:    "download", Emoji: "📥",
		DetailedFn: basic.GetHelpMirror,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		download.HandleMirror(s, m, m.CommandArguments())
	})

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "leech", Aliases: []string{"l"},
		Description: i18n.Text{Indonesian: "Download file dari URL ke Telegram", English: "Download a file from a URL to Telegram"},
		Category:    "download", Emoji: "📤",
		DetailedFn: basic.GetHelpLeech,
	}, func(s *service.BotService, m *tgbotapi.Message) { download.HandleLeech(s, m, m.CommandArguments()) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "viking", Aliases: []string{"v"},
		Description: i18n.Text{Indonesian: "Upload ke Viking File host", English: "Upload to Viking File"},
		Category:    "download", Emoji: "⚔️",
		DetailedFn: basic.GetHelpViking,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		s.HandleViking(m, m.CommandArguments())
	})

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "ytdlp", Aliases: []string{"y", "yt"},
		Description: i18n.Text{Indonesian: "Download video via YT-DLP ke Drive", English: "Download a video with YT-DLP to Drive"},
		Category:    "download", Emoji: "🎬",
		DetailedFn: basic.GetHelpYTDLP,
	}, func(s *service.BotService, m *tgbotapi.Message) { download.HandleYTDLP(s, m, m.CommandArguments()) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "ytdlpleech", Aliases: []string{"yl"},
		Description: i18n.Text{Indonesian: "Download video via YT-DLP ke Telegram", English: "Download a video with YT-DLP to Telegram"},
		Category:    "download", Emoji: "🎬",
		DetailedFn: basic.GetHelpYTDLPLeech,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		download.HandleYTDLPLeech(s, m, m.CommandArguments())
	})

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "torrent", Aliases: []string{"t"},
		Description: i18n.Text{Indonesian: "Download dari magnet/file torrent", English: "Download via magnet/torrent file"},
		Category:    "download", Emoji: "🧲",
		DetailedFn: basic.GetHelpTorrent,
	}, func(s *service.BotService, m *tgbotapi.Message) { download.HandleTorrent(s, m, m.CommandArguments()) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "clone", Aliases: []string{"cl"},
		Description: i18n.Text{Indonesian: "Salin file/folder Google Drive", English: "Clone Google Drive file/folder"},
		Category:    "download", Emoji: "📋",
		DetailedFn: basic.GetHelpClone,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		s.HandleClone(m, m.CommandArguments())
	})
}

func setupAdminRoutes(r *router.Router) {
	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "status", Aliases: []string{"st"},
		Description: i18n.Text{Indonesian: "Tampilkan task aktif", English: "Show active tasks"},
		Category:    "monitor", Emoji: "📊",
		DetailedFn: basic.GetHelpStatus,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		s.HandleStatus(m)
	})

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "cancel", Aliases: []string{"c"},
		Description: i18n.Text{Indonesian: "Batalkan satu task", English: "Cancel a specific task"},
		Category:    "task", Emoji: "❌",
		DetailedFn: basic.GetHelpCancel,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		s.HandleCancel(m, m.CommandArguments())
	})

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "cancelall",
		Description: i18n.Text{Indonesian: "Batalkan semua task aktif", English: "Cancel all active tasks"},
		Category:    "task", Emoji: "🚫",
		DetailedFn: basic.GetHelpCancelAll,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		s.HandleCancelAll(m)
	})

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "notify",
		Description: i18n.Text{Indonesian: "Atur webhook untuk notifikasi task", English: "Set webhook URL for task completion notifications"},
		Category:    "task", Emoji: "🔔",
		DetailedFn: basic.GetHelpNotify,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		basic.HandleNotify(s, m, m.CommandArguments())
	})

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "search", Aliases: []string{"searchall"},
		Description: i18n.Text{Indonesian: "Cari torrent di beberapa tracker", English: "Search torrents from trackers"},
		Category:    "download", Emoji: "🔍",
		DetailedFn: basic.GetHelpSearch,
	}, func(s *service.BotService, m *tgbotapi.Message) { search.HandleSearch(s, m, m.CommandArguments()) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "batch",
		Description: i18n.Text{Indonesian: "Download banyak URL sekaligus", English: "Batch download multiple URLs"},
		Category:    "download", Emoji: "📦",
		DetailedFn: basic.GetHelpBatch,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		s.HandleBatch(m, m.CommandArguments())
	})

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "authorize",
		Description: i18n.Text{Indonesian: "Beri user akses ke bot", English: "Grant user access to bot"},
		Category:    "admin", Emoji: "✅",
		DetailedFn: basic.GetHelpAuthorize,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		admin.HandleAuth(s, m, m.CommandArguments())
	})

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "unauthorize",
		Description: i18n.Text{Indonesian: "Cabut akses user", English: "Revoke user access"},
		Category:    "admin", Emoji: "❌",
		DetailedFn: basic.GetHelpUnauthorize,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		admin.HandleUnauth(s, m, m.CommandArguments())
	})

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "removeuser",
		Description: i18n.Text{Indonesian: "Hapus user dari database", English: "Remove user from database"},
		Category:    "admin", Emoji: "🗑️",
		DetailedFn: basic.GetHelpRemoveUser,
	}, func(s *service.BotService, m *tgbotapi.Message) { admin.RemoveUserHandler(s, m, m.CommandArguments()) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "setrole",
		Description: i18n.Text{Indonesian: "Atur role user", English: "Set user role"},
		Category:    "admin", Emoji: "👤",
		DetailedFn: basic.GetHelpSetRole,
	}, func(s *service.BotService, m *tgbotapi.Message) { admin.SetRoleHandler(s, m, m.CommandArguments()) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "setlimit",
		Description: i18n.Text{Indonesian: "Atur batas download user", English: "Set user download limit"},
		Category:    "admin", Emoji: "📏",
		DetailedFn: basic.GetHelpSetLimit,
	}, func(s *service.BotService, m *tgbotapi.Message) { admin.SetLimitHandler(s, m, m.CommandArguments()) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "setexpire",
		Description: i18n.Text{Indonesian: "Atur masa aktif user", English: "Set user access expiry"},
		Category:    "admin", Emoji: "⏰",
		DetailedFn: basic.GetHelpSetExpire,
	}, func(s *service.BotService, m *tgbotapi.Message) { admin.SetExpireHandler(s, m, m.CommandArguments()) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "users",
		Description: i18n.Text{Indonesian: "Tampilkan semua user", English: "List all registered users"},
		Category:    "admin", Emoji: "👥",
		DetailedFn: basic.GetHelpUsers,
	}, func(s *service.BotService, m *tgbotapi.Message) { admin.HandleUserList(s, m) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "setalertchannel",
		Description: i18n.Text{Indonesian: "Atur channel peringatan", English: "Set error alert channel"},
		Category:    "admin", Emoji: "🚨",
		DetailedFn: basic.GetHelpSetAlertChannel,
	}, func(s *service.BotService, m *tgbotapi.Message) {
		s.HandleSetAlertChannel(m, m.CommandArguments())
	})

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "system",
		Description: i18n.Text{Indonesian: "Info sistem (RAM, disk)", English: "System info (RAM, disk)"},
		Category:    "monitor", Emoji: "🖥️",
		DetailedFn: basic.GetHelpSystem,
	}, func(s *service.BotService, m *tgbotapi.Message) { basic.HandleSystem(s, m) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "health",
		Description: i18n.Text{Indonesian: "Cek kesehatan semua komponen", English: "Health check all components"},
		Category:    "monitor", Emoji: "🏥",
		DetailedFn: basic.GetHelpHealth,
	}, func(s *service.BotService, m *tgbotapi.Message) { basic.HandleHealth(s, m) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "logs",
		Description: i18n.Text{Indonesian: "Lihat log bot", English: "View bot logs"},
		Category:    "monitor", Emoji: "📜",
		DetailedFn: basic.GetHelpLogs,
	}, func(s *service.BotService, m *tgbotapi.Message) { basic.HandleLogs(s, m, m.CommandArguments()) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "join",
		Description: i18n.Text{Indonesian: "Gabung ke channel Telegram lewat userbot", English: "Join Telegram channel via userbot"},
		Category:    "general", Emoji: "📢",
		DetailedFn: basic.GetHelpJoin,
	}, func(s *service.BotService, m *tgbotapi.Message) { basic.HandleJoin(s, m, m.CommandArguments()) })
}

func setupFileManagerRoutes(r *router.Router) {
	fmHandler := func(s *service.BotService, m *tgbotapi.Message) {
		cmd := m.Command()
		args := m.CommandArguments()
		switch cmd {
		case "ls", "dir":
			file.HandleDriveList(s, m, args)
		case "mkdir":
			file.HandleDriveMkdir(s, m, args)
		case "rm":
			file.HandleDriveDelete(s, m, args)
		case "mv":
			file.HandleDriveMove(s, m, args)
		case "share":
			file.HandleDriveShare(s, m, args)
		case "find":
			file.HandleDriveSearch(s, m, args)
		}
	}

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name: "ls", Aliases: []string{"dir"},
		Description: i18n.Text{Indonesian: "Lihat isi cloud storage", English: "List files in cloud storage"},
		Category:    "files", Emoji: "📂",
		DetailedFn: basic.GetHelpLs,
	}, fmHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "mkdir",
		Description: i18n.Text{Indonesian: "Buat folder di cloud storage", English: "Create folder in cloud storage"},
		Category:    "files", Emoji: "📁",
		DetailedFn: basic.GetHelpMkdir,
	}, fmHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "rm",
		Description: i18n.Text{Indonesian: "Hapus file/folder di storage", English: "Delete file/folder from storage"},
		Category:    "files", Emoji: "🗑️",
		DetailedFn: basic.GetHelpRm,
	}, fmHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "mv",
		Description: i18n.Text{Indonesian: "Pindahkan/ganti nama file di storage", English: "Move/rename file in storage"},
		Category:    "files", Emoji: "📦",
		DetailedFn: basic.GetHelpMv,
	}, fmHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "share",
		Description: i18n.Text{Indonesian: "Buat link berbagi untuk file", English: "Generate share link for file"},
		Category:    "files", Emoji: "🔗",
		DetailedFn: basic.GetHelpShare,
	}, fmHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "find",
		Description: i18n.Text{Indonesian: "Cari file di cloud storage", English: "Search files in cloud storage"},
		Category:    "files", Emoji: "🔍",
		DetailedFn: basic.GetHelpFind,
	}, fmHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "storages",
		Description: i18n.Text{Indonesian: "Tampilkan storage yang tersedia", English: "List available storage providers"},
		Category:    "storage", Emoji: "📋",
		DetailedFn: basic.GetHelpStorages,
	}, func(s *service.BotService, m *tgbotapi.Message) { storage.HandleStorages(s, m) })

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "setstorage",
		Description: i18n.Text{Indonesian: "Atur storage yang dipakai", English: "Set active storage provider"},
		Category:    "storage", Emoji: "⚙️",
		DetailedFn: basic.GetHelpSetStorage,
	}, func(s *service.BotService, m *tgbotapi.Message) { storage.HandleSetStorage(s, m, m.CommandArguments()) })
}

func setupMediaRoutes(r *router.Router) {
	mediaHandler := func(s *service.BotService, m *tgbotapi.Message) {
		cmd := m.Command()
		args := m.CommandArguments()
		switch cmd {
		case "extractaudio":
			media.HandleExtractAudio(s, m, args)
		case "compress":
			media.HandleCompressVideo(s, m, args)
		case "thumbnail":
			media.HandleGenerateThumbnail(s, m, args)
		case "screenshots":
			media.HandleScreenshots(s, m, args)
		case "subtitle":
			media.HandleEmbedSubtitle(s, m, args)
		case "hardsub":
			media.HandleHardsub(s, m, args)
		case "rescale":
			media.HandleRescale(s, m, args)
		case "convert":
			media.HandleConvertFormat(s, m, args)
		case "mediainfo":
			media.HandleMediaInfo(s, m, args)
		}
	}

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "extractaudio",
		Description: i18n.Text{Indonesian: "Ambil audio dari video (MP3)", English: "Extract audio from video (MP3)"},
		Category:    "media", Emoji: "🎵",
		DetailedFn: basic.GetHelpExtractAudio,
	}, mediaHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "compress",
		Description: i18n.Text{Indonesian: "Kompres ukuran video", English: "Compress video size"},
		Category:    "media", Emoji: "🗜️",
		DetailedFn: basic.GetHelpCompress,
	}, mediaHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "thumbnail",
		Description: i18n.Text{Indonesian: "Buat thumbnail dari video", English: "Generate thumbnail from video"},
		Category:    "media", Emoji: "🖼️",
		DetailedFn: basic.GetHelpThumbnail,
	}, mediaHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "screenshots",
		Description: i18n.Text{Indonesian: "Ambil beberapa screenshot", English: "Generate multiple screenshots"},
		Category:    "media", Emoji: "📸",
		DetailedFn: basic.GetHelpScreenshots,
	}, mediaHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "subtitle",
		Description: i18n.Text{Indonesian: "Tambahkan subtitle", English: "Embed soft subtitles"},
		Category:    "media", Emoji: "💬",
		DetailedFn: basic.GetHelpSubtitle,
	}, mediaHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "hardsub",
		Description: i18n.Text{Indonesian: "Bakar subtitle ke video", English: "Burn subtitles permanently"},
		Category:    "media", Emoji: "🔥",
		DetailedFn: basic.GetHelpHardsub,
	}, mediaHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "rescale",
		Description: i18n.Text{Indonesian: "Ubah resolusi video", English: "Change video resolution"},
		Category:    "media", Emoji: "📐",
		DetailedFn: basic.GetHelpRescale,
	}, mediaHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "convert",
		Description: i18n.Text{Indonesian: "Ubah format file", English: "Convert file format"},
		Category:    "media", Emoji: "🔄",
		DetailedFn: basic.GetHelpConvert,
	}, mediaHandler)

	r.RegisterCommandWithInfo(router.CommandInfo{
		Name:        "mediainfo",
		Description: i18n.Text{Indonesian: "Info detail file media", English: "Show detailed media info"},
		Category:    "media", Emoji: "ℹ️",
		DetailedFn: basic.GetHelpMediaInfo,
	}, mediaHandler)
}

func setupCallbackRoutes(r *router.Router) {
	r.RegisterCallback("dashboard", func(s *service.BotService, cb *tgbotapi.CallbackQuery) {
		if !ensureCallbackMessage(s, cb, "dashboard") {
			return
		}
		basic.HandleDashboardCallback(s, cb)
	})
	r.RegisterCallback("help", func(s *service.BotService, cb *tgbotapi.CallbackQuery) {
		if !ensureCallbackMessage(s, cb, "help") {
			return
		}
		basic.HandleHelpCallback(s, cb)
	})
	r.RegisterCallback("refresh_status", func(s *service.BotService, cb *tgbotapi.CallbackQuery) {
		if !ensureCallbackMessage(s, cb, "refresh_status") {
			return
		}
		s.HandleRefreshStatusCallback(cb)
	})

	searchHandler := func(s *service.BotService, cb *tgbotapi.CallbackQuery) {
		if !ensureCallbackMessage(s, cb, "search") {
			return
		}
		parts := strings.Split(cb.Data, ":")
		if parts[0] == "t_search" {
			search.HandleSearchCallback(s, cb, parts)
		} else {
			search.HandleSearchNavCallback(s, cb, parts)
		}
	}
	r.RegisterCallback("t_search", searchHandler)
	r.RegisterCallback("t_page", searchHandler)
	r.RegisterCallback("t_item", searchHandler)
	r.RegisterCallback("t_back", searchHandler)
	r.RegisterCallback("t_close", searchHandler)

	taskActionHandler := func(s *service.BotService, cb *tgbotapi.CallbackQuery) {
		if !ensureCallbackMessage(s, cb, "task_action") {
			return
		}
		parts := strings.Split(cb.Data, ":")
		switch parts[0] {
		case "ytdlp_q":
			download.YTDLPQualityCallbackHandler(s, cb, parts)
		case "settings":
			s.HandleSettingsCallback(cb, parts)
		case "torrent_sel":
			download.HandleTorrentSelectionCallback(s, cb, parts)
		}
	}
	r.RegisterCallback("ytdlp_q", taskActionHandler)
	r.RegisterCallback("settings", taskActionHandler)
	r.RegisterCallback("torrent_sel", taskActionHandler)

	systemHandler := func(s *service.BotService, cb *tgbotapi.CallbackQuery) {
		if !ensureCallbackMessage(s, cb, "system") {
			return
		}
		parts := strings.Split(cb.Data, ":")
		switch parts[0] {
		case "stats":
			basic.HandleStatsCallback(s, cb, parts)
		case "storage":
			storage.HandleStorageCallback(s, cb, parts)
		case "drive", "dr":
			file.HandleDriveCallback(s, cb, parts)
		}
	}
	r.RegisterCallback("stats", systemHandler)
	r.RegisterCallback("storage", systemHandler)
	r.RegisterCallback("drive", systemHandler)
	r.RegisterCallback("dr", systemHandler)

	r.RegisterCallback("media_m", func(s *service.BotService, cb *tgbotapi.CallbackQuery) {
		if !ensureCallbackMessage(s, cb, "media_m") {
			return
		}
		parts := strings.Split(cb.Data, ":")
		media.HandleMediaMirrorCallback(s, cb, parts)
	})
}

func ensureCallbackMessage(s *service.BotService, cb *tgbotapi.CallbackQuery, route string) bool {
	lang := s.GetUserLanguage(cb.From.ID)
	if cb == nil {
		slog.Warn("Ignoring nil callback", "route", route)
		return false
	}
	if cb.Message == nil {
		slog.Warn("Ignoring callback without message", "route", route, "data", cb.Data)
		if cb.ID != "" {
			_, _ = s.Bot.Request(tgbotapi.NewCallback(cb.ID, i18n.Pick(lang, "Tombol ini sudah tidak berlaku", "This button no longer works")))
		}
		return false
	}
	return true
}
