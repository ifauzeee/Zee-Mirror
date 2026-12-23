package i18n

import "fmt"

var translations = map[string]map[string]string{
	"id": {
		"extracting":                  "Mengekstrak",
		"zipping":                     "Mengompres",
		"invalid_url":                 "❌ *URL Tidak Valid*\n\nBerikan URL yang benar\\.",
		"reply_required":              "❌ *Error*\n\nReply ke file atau berikan URL\\.",
		"ytdlp_analysis":              "🎬 Menganalisa kualitas video…",
		"ytdlp_analysis_failed":       "❌ *Gagal menganalisa video:* %s\n\n_Pastikan URL valid atau coba lagi nanti\\._",
		"ytdlp_select_quality":        "📽️ *Pilih Kualitas Video*\n\nVideo ini mendukung resolusi berikut:",
		"ytdlp_no_resolution":         "📽️ *Pilih Kualitas Video*\n\nResolusi tidak terdeteksi, gunakan kualitas terbaik:",
		"torrent_select_all":          "📦 Pilih Semua",
		"torrent_cancel":              "❌ Batal",
		"telegram_file_limit":         "\n\n⚠️ *Limitasi Telegram:* Bot hanya dapat mengunduh file hingga 20MB melalui server resmi\\. Gunakan *Local Bot API Server* untuk mengunduh file hingga 2GB\\.",
		"no_active_tasks":             "❌ *Tidak ada task aktif\\.*",
		"dashboard_refreshed":         "🔄 Status diperbarui",
		"task_cancelled":              "Task `%s` telah dibatalkan\\.",
		"batch_cancelled":             "Batch `%s` dibatalkan",
		"sub_task_cancelled":          "Sub\\-Task `%s` dibatalkan",
		"task_not_found":              "Task/Batch `%s` tidak ditemukan",
		"admin_only":                  "Fitur ini hanya untuk Admin/Owner\\.",
		"not_task_owner":              "Hanya pemilik task atau Admin yang bisa membatalkannya\\.",
		"all_tasks_cancelled":         "%d tugas/batch aktif telah dibatalkan\\.",
		"status_completed":            "Selesai\\!",
		"status_failed":               "Gagal\\!",
		"queued":                      "Antre",
		"downloading":                 "Mendownload",
		"fetching":                    "Mengambil dari Telegram",
		"uploading":                   "Mengupload",
		"processing":                  "Memproses",
		"completed":                   "Selesai",
		"failed":                      "Gagal",
		"cancelled":                   "Dibatalkan",
		"invalid_magnet":              "❌ *Error*\n\nBerikan magnet link\\.",
		"torrent_menu_text":           "🧲 *TORRENT*\n━━━━━━━━━━━━━━━━━━━━━━\n\nPilih opsi download untuk torrent ini:\n\n📦 *Pilih Semua* \\- Unduh semua file dalam torrent\n📂 *Pilih File* \\- Unduh file tertentu saja",
		"torrent_browse_title":        "📂 *Daftar File Torrent*\nTotal: %d file\n\n_Pilih file yang ingin didownload_",
		"torrent_start_selected":      "🚀 Unduh Pilihan",
		"welcome_title":               "ZEE\\-MIRROR BOT",
		"welcome_content":             "👋 Hai, *%s*\\!\n\nSelamat datang di *ZEE\\-MIRROR*\\.\nBot serbaguna untuk Mirror, Leech, dan Media Tools\\.\n\n🚀 *Didesain untuk kecepatan dan kemudahan\\.*",
		"help_title":                  "PANDUAN BANTUAN",
		"help_content":                "Silakan pilih kategori bantuan di bawah untuk melihat detail fungsi dan panduan penggunaan\\.\n\n💡 *Klik tombol untuk membuka sub menu\\.*",
		"settings_title":              "Pengaturan Bot",
		"settings_auto_delete":        "Hapus Pesan Otomatis",
		"settings_auto_delete_desc":   "Hapus pesan status setelah task selesai \\(60 detik\\)",
		"settings_default_mode":       "Mode Bawaan",
		"settings_default_mode_desc":  "Mode yang digunakan saat tidak ada flag",
		"settings_ytdlp_quality":      "Kualitas YT\\-DLP",
		"settings_ytdlp_quality_desc": "Kualitas default untuk YT\\-DLP",
		"settings_cookies":            "Cookies",
		"settings_cookies_desc":       "Status file cookies untuk situs yang butuh login",
		"settings_language":           "Bahasa",
		"settings_footer":             "Klik tombol di bawah untuk mengubah pengaturan\\.",
		"settings_cookies_missing":    "Belum ada",
		"settings_cookies_installed":  "Terpasang",
		"settings_select_language":    "🌐 *Pilih Bahasa*",
	},
	"en": {
		"extracting":                  "Extracting",
		"zipping":                     "Zipping",
		"invalid_url":                 "❌ *Invalid URL*\n\nPlease provide a correct URL\\.",
		"reply_required":              "❌ *Error*\n\nReply to a file or provide a URL\\.",
		"ytdlp_analysis":              "🎬 Analyzing video quality...",
		"ytdlp_analysis_failed":       "❌ *Failed to analyze video:* %s\n\n_Make sure the URL is valid or try again later\\._",
		"ytdlp_select_quality":        "📽️ *Select Video Quality*\n\nThis video supports the following resolutions:",
		"ytdlp_no_resolution":         "📽️ *Select Video Quality*\n\nResolution not detected, using best quality:",
		"torrent_select_all":          "📦 Select All",
		"torrent_cancel":              "❌ Cancel",
		"telegram_file_limit":         "\n\n⚠️ *Telegram Limitation:* Regular bot only supports files up to 20MB\\. Use *Local Bot API Server* to download files up to 2GB\\.",
		"no_active_tasks":             "❌ *No active tasks\\.*",
		"dashboard_refreshed":         "🔄 Dashboard refreshed",
		"task_cancelled":              "Task `%s` has been cancelled\\.",
		"batch_cancelled":             "Batch `%s` cancelled",
		"sub_task_cancelled":          "Sub\\-Task `%s` cancelled",
		"task_not_found":              "Task/Batch `%s` not found",
		"admin_only":                  "This feature is for Admin/Owner only\\.",
		"not_task_owner":              "Only the task owner or an Admin can cancel it\\.",
		"all_tasks_cancelled":         "%d active tasks/batches have been cancelled\\.",
		"status_completed":            "Completed\\!",
		"status_failed":               "Failed\\!",
		"queued":                      "Queuing",
		"downloading":                 "Downloading",
		"fetching":                    "Fetching from Telegram",
		"uploading":                   "Uploading",
		"processing":                  "Processing",
		"completed":                   "Completed",
		"failed":                      "Failed",
		"cancelled":                   "Cancelled",
		"invalid_magnet":              "❌ *Error*\n\nPlease provide a magnet link\\.",
		"torrent_menu_text":           "🧲 *TORRENT*\n━━━━━━━━━━━━━━━━━━━━━━\n\nChoose download options for this torrent:\n\n📦 *Select All* \\- Download all files in the torrent\n📂 *Choose Files* \\- Download only some of them",
		"torrent_browse_title":        "📂 *Torrent File List*\nTotal: %d files\n\n_Choose which files to download_",
		"torrent_start_selected":      "🚀 Download Selected",
		"welcome_title":               "ZEE\\-MIRROR BOT",
		"welcome_content":             "👋 Hi, *%s*\\!\n\nWelcome to *ZEE\\-MIRROR*\\.\nA versatile bot for Mirror, Leech, and Media Tools\\.\n\n🚀 *Designed for speed and ease of use\\.*",
		"help_title":                  "HELP GUIDE",
		"help_content":                "Please select a help category below to see function details and usage guide\\.\n\n💡 *Click a button to open a sub menu\\.*",
		"settings_title":              "Bot Settings",
		"settings_auto_delete":        "Auto Delete Messages",
		"settings_auto_delete_desc":   "Delete status message after task completion \\(60s\\)",
		"settings_default_mode":       "Default Mode",
		"settings_default_mode_desc":  "Mode used when no flags are provided",
		"settings_ytdlp_quality":      "YT\\-DLP Quality",
		"settings_ytdlp_quality_desc": "Default quality for YT\\-DLP",
		"settings_cookies":            "Cookies",
		"settings_cookies_desc":       "Cookies file status for sites needing login",
		"settings_language":           "Language",
		"settings_footer":             "Click the buttons below to change settings\\.",
		"settings_cookies_missing":    "Missing",
		"settings_cookies_installed":  "Installed",
		"settings_select_language":    "🌐 *Select Language*",
	},
}

const english = "en"

// Pick returns the text in the language of the user, which is Indonesian unless they chose English.
func Pick(lang, indonesian, inEnglish string) string {
	if lang == english {
		return inEnglish
	}
	return indonesian
}

// Text is a text in both languages, for tables that are written before the user is known.
type Text struct{ Indonesian, English string }

func (t Text) In(lang string) string {
	return Pick(lang, t.Indonesian, t.English)
}

func T(lang, key string, args ...any) string {
	msg, ok := translations[Pick(lang, "id", english)][key]
	if !ok {
		return key
	}
	if len(args) > 0 {
		return fmt.Sprintf(msg, args...)
	}
	return msg
}
