package basic

import (
	"sort"
	"strings"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"
)

type HelpCommandEntry struct {
	Detail      func(lang string) string
	Name        string
	Description i18n.Text
	Category    string
	Emoji       string
	Aliases     []string
}

var registeredCommands []HelpCommandEntry

func SetRegisteredCommands(commands []HelpCommandEntry) {
	registeredCommands = commands
}

func GetHelpMirror(lang string) string {
	return service.HelpDetailMessage(lang,
		"📥 MIRROR",
		i18n.Pick(lang, "Upload file dari URL langsung ke Google Drive\\.\nFile akan disimpan di cloud storage tanpa menyimpan di server\\.", "Downloads a file from a URL and uploads it straight to Google Drive\\.\nNothing is kept on the server\\."),
		i18n.Pick(lang, "• `/mirror` atau `/m` <URL\\> ─ Download dan upload ke Drive\n• Reply ke file dengan `/mirror`\n\n⚙️ *FLAGS OPSIONAL*\n• `\\-n <nama\\>` ─ Rename file\n• `\\-z` ─ Zip file sebelum upload\n• `\\-uz` ─ Unzip setelah download\n• `\\-p <pass\\>` ─ Password zip/unzip\n• `remote:/folder` ─ Tujuan upload", "• `/mirror` or `/m` <URL\\> ─ Download and upload to Drive\n• Reply to a file with `/mirror`\n\n⚙️ *OPTIONAL FLAGS*\n• `\\-n <name\\>` ─ Rename the file\n• `\\-z` ─ Zip the file before the upload\n• `\\-uz` ─ Unzip after the download\n• `\\-p <pass\\>` ─ Zip/unzip password\n• `remote:/folder` ─ Upload destination"),
		"`/mirror https://example\\.com/file\\.zip`\n`/mirror \\-n \"My File\\.zip\" https://example\\.com/file\\.zip`\n`/mirror \\-z https://example\\.com/folder`\n`/mirror \\-uz \\-p secret https://file\\.7z`",
		"",
	)
}

func GetHelpLeech(lang string) string {
	return service.HelpDetailMessage(lang,
		"📤 LEECH",
		i18n.Pick(lang, "Download file dari URL ke server bot\\.\nFile akan dikirim langsung ke chat Telegram setelah selesai\\.", "Downloads a file from a URL to the bot server\\.\nThe file is sent to this Telegram chat when it is done\\."),
		i18n.Pick(lang, "• `/leech` atau `/l` <URL\\> ─ Download ke server\n• Reply ke file dengan `/leech`\n\n⚙️ *FLAGS OPSIONAL*\n• `\\-n <nama\\>` ─ Rename file\n• `\\-z` ─ Zip file sebelum kirim\n• `\\-uz` ─ Unzip setelah download\n• `\\-p <pass\\>` ─ Password zip/unzip", "• `/leech` or `/l` <URL\\> ─ Download to the server\n• Reply to a file with `/leech`\n\n⚙️ *OPTIONAL FLAGS*\n• `\\-n <name\\>` ─ Rename the file\n• `\\-z` ─ Zip the file before sending\n• `\\-uz` ─ Unzip after the download\n• `\\-p <pass\\>` ─ Zip/unzip password"),
		"`/leech https://example\\.com/video\\.mp4`\n`/leech \\-n \"My Video\\.mp4\" https://example\\.com/video\\.mp4`\n`/leech \\-uz https://archive\\.7z`",
		"",
	)
}

func GetHelpYTDLP(lang string) string {
	return service.HelpDetailMessage(lang,
		"🎬 YT-DLP MIRROR",
		i18n.Pick(lang, "Download video/audio dari 1000\\+ situs langsung ke Drive\\.\nMendukung YouTube, TikTok, Twitter/X, Instagram, Facebook, Vimeo, dll\\.", "Downloads video/audio from 1000\\+ sites straight to Drive\\.\nSupports YouTube, TikTok, Twitter/X, Instagram, Facebook, Vimeo and more\\."),
		i18n.Pick(lang, "• `/ytdlp` atau `/y` <URL\\> ─ Download dengan pilihan kualitas\n\n⚙️ *FLAGS OPSIONAL*\n• `\\-q <kualitas\\>` ─ Pilih kualitas \\(best, 1080p, 720p\\)\n• `\\-n <nama\\>` ─ Rename file\n• `\\-z` ─ Zip file\n• `\\-p <pass\\>` ─ Password zip\n\n✨ *FITUR*\n• Pilih kualitas video \\(360p\\-8K\\)\n• Download audio saja \\(MP3\\)\n• Subtitle otomatis", "• `/ytdlp` or `/y` <URL\\> ─ Download with a choice of quality\n\n⚙️ *OPTIONAL FLAGS*\n• `\\-q <quality\\>` ─ Choose the quality \\(best, 1080p, 720p\\)\n• `\\-n <name\\>` ─ Rename the file\n• `\\-z` ─ Zip the file\n• `\\-p <pass\\>` ─ Zip password\n\n✨ *FEATURES*\n• Choice of video quality \\(360p\\-8K\\)\n• Audio only \\(MP3\\)\n• Automatic subtitles"),
		"`/ytdlp https://youtube\\.com/watch?v=xxxxx`\n`/ytdlp \\-q 1080p https://tiktok\\.com/@user/video/123`",
		"",
	)
}

func GetHelpYTDLPLeech(lang string) string {
	return service.HelpDetailMessage(lang,
		"🎬 YT-DLP LEECH",
		i18n.Pick(lang, "Download video/audio dari 1000\\+ situs langsung ke Telegram\\.\nMendukung YouTube, TikTok, Twitter/X, Instagram, Facebook, Vimeo, dll\\.", "Downloads video/audio from 1000\\+ sites straight to Telegram\\.\nSupports YouTube, TikTok, Twitter/X, Instagram, Facebook, Vimeo and more\\."),
		i18n.Pick(lang, "• `/ytdlpleech` atau `/yl` <URL\\> ─ Download ke Telegram\n\n⚙️ *FLAGS OPSIONAL*\n• `\\-q <kualitas\\>` ─ Pilih kualitas \\(best, 1080p, 720p\\)\n• `\\-n <nama\\>` ─ Rename file\n• `\\-z` ─ Zip file\n• `\\-p <pass\\>` ─ Password zip\n\n✨ *FITUR*\n• Pilih kualitas video \\(360p\\-8K\\)\n• Kirim sebagai video Telegram", "• `/ytdlpleech` or `/yl` <URL\\> ─ Download to Telegram\n\n⚙️ *OPTIONAL FLAGS*\n• `\\-q <quality\\>` ─ Choose the quality \\(best, 1080p, 720p\\)\n• `\\-n <name\\>` ─ Rename the file\n• `\\-z` ─ Zip the file\n• `\\-p <pass\\>` ─ Zip password\n\n✨ *FEATURES*\n• Choice of video quality \\(360p\\-8K\\)\n• Sent as a Telegram video"),
		"`/ytdlpleech https://youtube\\.com/watch?v=xxxxx`",
		"",
	)
}

func GetHelpViking(lang string) string {
	return service.HelpDetailMessage(lang,
		"⚔️ VIKING FILE",
		i18n.Pick(lang, "Download dari URL dan upload ke ViKiNG FiLE\\.\nUpload anonim, atau ke akun bila hash akun sudah diatur\\.", "Downloads from a URL and uploads to ViKiNG FiLE\\.\nUploads anonymously, or to an account if its hash is set\\."),
		i18n.Pick(lang, "• `/viking` atau `/v` <URL\\> ─ Upload ke Viking\n\n⚙️ *FLAGS OPSIONAL*\n• `\\-n <nama\\>` ─ Rename file\n• `\\-z` ─ Zip file\n• `\\-p <pass\\>` ─ Password zip", "• `/viking` or `/v` <URL\\> ─ Upload to Viking\n\n⚙️ *OPTIONAL FLAGS*\n• `\\-n <name\\>` ─ Rename the file\n• `\\-z` ─ Zip the file\n• `\\-p <pass\\>` ─ Zip password"),
		"`/viking https://example\\.com/file\\.zip`",
		"",
	)
}

func GetHelpTorrent(lang string) string {
	return service.HelpDetailMessage(lang,
		"🧲 TORRENT",
		i18n.Pick(lang, "Download file via magnet link atau file torrent \\(\\.torrent\\)\\.\nBot akan otomatis mendeteksi jika Anda mengirim magnet link tanpa command\\.", "Downloads from a magnet link or a torrent file \\(\\.torrent\\)\\.\nA magnet link sent without a command is recognized too\\."),
		i18n.Pick(lang, "• `/torrent` atau `/t` <magnet\\> ─ Download dari magnet\n• Reply ke \\.torrent dengan `/torrent`\n• Kirim magnet link langsung \\(terdeteksi otomatis\\)\n\n⚙️ *FLAGS OPSIONAL*\n• `\\-n <nama\\>` ─ Rename file/folder\n• `\\-z` ─ Zip file sebelum upload\n• `\\-uz` ─ Unzip setelah download\n• `\\-p <pass\\>` ─ Password zip/unzip\n\n✨ *FITUR*\n• Magnet link dan file \\.torrent\n• Download dengan banyak koneksi\n• Download yang terputus dilanjutkan", "• `/torrent` or `/t` <magnet\\> ─ Download from a magnet link\n• Reply to a \\.torrent with `/torrent`\n• Send just the magnet link \\(recognized automatically\\)\n\n⚙️ *OPTIONAL FLAGS*\n• `\\-n <name\\>` ─ Rename the file/folder\n• `\\-z` ─ Zip the file before the upload\n• `\\-uz` ─ Unzip after the download\n• `\\-p <pass\\>` ─ Zip/unzip password\n\n✨ *FEATURES*\n• Magnet links and \\.torrent files\n• Downloads over many connections\n• Interrupted downloads continue"),
		"`/torrent magnet:?xt=urn:btih:xxxxx`\n`/torrent \\-z magnet:?xt=urn:btih:xxxxx`",
		i18n.Pick(lang, "💡 *DETEKSI OTOMATIS:* Anda bisa langsung mengirim magnet link, bot akan otomatis memprosesnya\\.", "💡 *AUTO\\-DETECT:* Just send a magnet link and the bot takes care of it\\."),
	)
}

func GetHelpClone(lang string) string {
	return service.HelpDetailMessage(lang,
		"📋 CLONE",
		i18n.Pick(lang, "Clone/salin file atau folder dari Google Drive ke Drive tujuan\\.", "Copies a Google Drive file or folder to the destination Drive\\."),
		i18n.Pick(lang, "• `/clone` atau `/cl` <drive\\_url\\> ─ Clone ke storage aktif\n\n🔗 *URL YANG DIDUKUNG*\n• `drive\\.google\\.com/file/d/xxx`\n• `drive\\.google\\.com/drive/folders/xxx`\n• `drive\\.google\\.com/open?id=xxx`", "• `/clone` or `/cl` <drive\\_url\\> ─ Clone to the active storage\n\n🔗 *SUPPORTED URLS*\n• `drive\\.google\\.com/file/d/xxx`\n• `drive\\.google\\.com/drive/folders/xxx`\n• `drive\\.google\\.com/open?id=xxx`"),
		"`/clone https://drive\\.google\\.com/file/d/abc123`",
		"",
	)
}

func GetHelpBatch(lang string) string {
	return service.HelpDetailMessage(lang,
		"📦 BATCH",
		i18n.Pick(lang, "Download banyak URL sekaligus dalam satu batch\\.", "Downloads several URLs at once in one batch\\."),
		i18n.Pick(lang, "```\n/batch\nURL1\nURL2\nURL3\n```\n\n⚙️ *FLAGS OPSIONAL* \\(baris pertama\\)\n• `\\-name <nama\\>` ─ Nama batch\n• `\\-z` / `\\-zip` ─ Zip semua hasil\n• `\\-p <pass\\>` ─ Password zip\n\n✨ *FITUR*\n• Download bersamaan\n• Progres setiap URL\n• Dicoba lagi otomatis jika gagal", "```\n/batch\nURL1\nURL2\nURL3\n```\n\n⚙️ *OPTIONAL FLAGS* \\(first line\\)\n• `\\-name <name\\>` ─ Name of the batch\n• `\\-z` / `\\-zip` ─ Zip all results\n• `\\-p <pass\\>` ─ Zip password\n\n✨ *FEATURES*\n• Parallel downloads\n• Progress per URL\n• Automatic retry after a failure"),
		"```\n/batch\nhttps://file1.com/a.zip\nhttps://file2.com/b.zip\n```\n\n```\n/batch -name Liburan -z\nhttps://photo.com/a.jpg\nhttps://photo.com/b.jpg\n```",
		"",
	)
}

func GetHelpSearch(lang string) string {
	return service.HelpDetailMessage(lang,
		"🔍 SEARCH",
		i18n.Pick(lang, "Cari torrent dari berbagai sumber/tracker\\.", "Searches torrents on several trackers\\."),
		i18n.Pick(lang, "• `/search <kata kunci\\>` ─ Pilih sumber lalu cari\n• `/searchall <kata kunci\\>` ─ Cari di semua sumber\n\n✨ *FITUR*\n• Beberapa tracker sekaligus\n• Hasil dibagi per halaman\n• Magnet link di setiap hasil", "• `/search <keyword\\>` ─ Choose a source, then search\n• `/searchall <keyword\\>` ─ Search all sources\n\n✨ *FEATURES*\n• Several trackers at once\n• Results in pages\n• A magnet link for every result"),
		"`/search ubuntu 22\\.04`\n`/search archlinux iso`",
		"",
	)
}

func GetHelpStatus(lang string) string {
	return service.HelpDetailMessage(lang,
		"📊 STATUS",
		i18n.Pick(lang, "Melihat semua task yang sedang aktif \\(download/upload\\)\\.", "Shows all active tasks \\(downloads/uploads\\)\\."),
		i18n.Pick(lang, "• `/status` atau `/st` ─ Tampilkan semua task aktif\n\n📋 *INFO DITAMPILKAN*\n• Nama file\n• Progres \\(%\\)\n• Kecepatan download/upload\n• Perkiraan waktu selesai\n• Status task\n\n🔘 *TOMBOL AKSI*\n• Perbarui ─ Muat status terbaru\n• /cancel ─ Batalkan task", "• `/status` or `/st` ─ Show all active tasks\n\n📋 *SHOWN*\n• File name\n• Progress \\(%\\)\n• Download/upload speed\n• Estimated time left\n• Task status\n\n🔘 *ACTIONS*\n• Refresh ─ Load the latest status\n• /cancel ─ Cancel a task"),
		"`/status`",
		"",
	)
}

func GetHelpStats(lang string) string {
	return service.HelpDetailMessage(lang,
		"📈 STATS",
		i18n.Pick(lang, "Melihat statistik penggunaan bot\\.", "Shows how much the bot is used\\."),
		i18n.Pick(lang, "• `/stats` ─ Tampilkan statistik\n\n📋 *INFO DITAMPILKAN*\n• Jumlah task\n• Task selesai dan gagal\n• Data yang diproses\n• Statistik harian, mingguan, dan bulanan", "• `/stats` ─ Show the statistics\n\n📋 *SHOWN*\n• Number of tasks\n• Completed and failed tasks\n• Amount of data\n• Daily, weekly and monthly statistics"),
		"`/stats`",
		"",
	)
}

func GetHelpSystem(lang string) string {
	return service.HelpDetailMessage(lang,
		"🖥️ SYSTEM",
		i18n.Pick(lang, "Melihat pemakaian sumber daya server\\.", "Shows the resource usage of the server\\."),
		i18n.Pick(lang, "• `/system` ─ Tampilkan info sistem\n\n📋 *INFO DITAMPILKAN*\n• Lama bot berjalan\n• Task aktif dan antrean\n• Pemakaian RAM\n• Pemakaian disk", "• `/system` ─ Show system info\n\n📋 *SHOWN*\n• Uptime of the bot\n• Active and queued tasks\n• RAM usage\n• Disk usage"),
		"`/system`",
		"",
	)
}

func GetHelpHealth(lang string) string {
	return service.HelpDetailMessage(lang,
		"🏥 HEALTH",
		i18n.Pick(lang, "Mengecek kesehatan semua komponen bot\\.", "Checks the health of every part of the bot\\."),
		i18n.Pick(lang, "• `/health` ─ Cek kesehatan sistem\n\n🔍 *KOMPONEN YANG DICEK*\n• Aria2\n• Rclone\n• Ruang disk\n• Database\n• Folder download", "• `/health` ─ Check the system\n\n🔍 *CHECKED*\n• Aria2\n• Rclone\n• Disk space\n• Database\n• Download folder"),
		"`/health`",
		"",
	)
}

func GetHelpLogs(lang string) string {
	return service.HelpDetailMessage(lang,
		"📜 LOGS",
		i18n.Pick(lang, "Melihat log aktivitas bot\\.", "Shows the log of the bot\\."),
		i18n.Pick(lang, "• `/logs` ─ Lihat 50 baris terakhir\n• `/logs <n\\>` ─ Lihat n baris terakhir\n• `/logs file` ─ Kirim seluruh file log", "• `/logs` ─ Show the last 50 lines\n• `/logs <n\\>` ─ Show the last n lines\n• `/logs file` ─ Send the whole log file"),
		i18n.Pick(lang, "`/logs` ─ Default 50 baris\n`/logs 100` ─ 100 baris terakhir\n`/logs 20` ─ 20 baris terakhir", "`/logs` ─ 50 lines\n`/logs 100` ─ Last 100 lines\n`/logs 20` ─ Last 20 lines"),
		"",
	)
}

func GetHelpPing(lang string) string {
	return service.HelpDetailMessage(lang,
		"🏓 PING",
		i18n.Pick(lang, "Mengecek waktu respons bot\\.", "Checks the response time of the bot\\."),
		i18n.Pick(lang, "• `/ping` ─ Cek waktu respons \\(ms\\)", "• `/ping` ─ Check the response time \\(ms\\)"),
		"`/ping`",
		"",
	)
}

func GetHelpSpeed(lang string) string {
	return service.HelpDetailMessage(lang,
		"🚀 SPEED",
		i18n.Pick(lang, "Test kecepatan internet server\\.", "Tests the internet speed of the server\\."),
		i18n.Pick(lang, "• `/speed` ─ Jalankan speedtest\n\n📋 *INFO DITAMPILKAN*\n• Kecepatan download\n• Kecepatan upload\n• Ping", "• `/speed` ─ Run a speedtest\n\n📋 *SHOWN*\n• Download speed\n• Upload speed\n• Ping"),
		"`/speed`",
		"",
	)
}

func GetHelpLs(lang string) string {
	return service.HelpDetailMessage(lang,
		"📂 LIST (LS / DIR)",
		i18n.Pick(lang, "Melihat isi folder di cloud storage\\.\nPerintah ini mendukung navigasi interaktif melalui tombol\\.", "Shows a folder in the cloud storage\\.\nUse the buttons to move between folders\\."),
		i18n.Pick(lang, "• `/ls` ─ Lihat folder utama\n• `/dir` ─ Sama dengan /ls\n• `/ls <path\\>` ─ Lihat folder tertentu", "• `/ls` ─ Show the main folder\n• `/dir` ─ Same as /ls\n• `/ls <path\\>` ─ Show a folder"),
		i18n.Pick(lang, "`/ls` ─ Folder utama\n`/ls Movies` ─ Folder Movies\n`/ls Movies/2024` ─ Subfolder", "`/ls` ─ Main folder\n`/ls Movies` ─ Folder Movies\n`/ls Movies/2024` ─ Subfolder"),
		i18n.Pick(lang, "💡 *TIP:* Anda bisa klik nama folder di tombol untuk masuk ke dalam folder tersebut\\.", "💡 *TIP:* Press the name of a folder to open it\\."),
	)
}

func GetHelpMkdir(lang string) string {
	return service.HelpDetailMessage(lang,
		"📁 MKDIR",
		i18n.Pick(lang, "Membuat folder baru di cloud storage\\.", "Creates a folder in the cloud storage\\."),
		i18n.Pick(lang, "• `/mkdir <nama\\_folder\\>` ─ Buat folder", "• `/mkdir <folder\\_name\\>` ─ Create a folder"),
		"`/mkdir Movies`\n`/mkdir Backup/2024`",
		"",
	)
}

func GetHelpRm(lang string) string {
	return service.HelpDetailMessage(lang,
		"🗑️ REMOVE (RM)",
		i18n.Pick(lang, "Menghapus file atau folder di cloud storage\\.", "Deletes a file or folder from the cloud storage\\."),
		i18n.Pick(lang, "• `/rm <nama\\>` ─ Hapus file/folder\n\n⚠️ *PERINGATAN*\nPenghapusan bersifat permanen\\!", "• `/rm <name\\>` ─ Delete a file/folder\n\n⚠️ *WARNING*\nThis cannot be undone\\!"),
		"`/rm old_file\\.zip`\n`/rm Temp/cache`",
		"",
	)
}

func GetHelpMv(lang string) string {
	return service.HelpDetailMessage(lang,
		"📦 MOVE (MV)",
		i18n.Pick(lang, "Memindahkan file/folder ke lokasi lain atau ganti nama\\.", "Moves or renames a file/folder\\."),
		i18n.Pick(lang, "• `/mv <sumber\\> <tujuan\\>`\n• `/mv <sumber\\> | <tujuan\\>` ─ Untuk nama dengan spasi", "• `/mv <source\\> <destination\\>`\n• `/mv <source\\> | <destination\\>` ─ For names with spaces"),
		"`/mv file\\.zip Backup/`\n`/mv old\\.mp4 new\\.mp4`",
		"",
	)
}

func GetHelpShare(lang string) string {
	return service.HelpDetailMessage(lang,
		"🔗 SHARE",
		i18n.Pick(lang, "Membuat link berbagi untuk file/folder\\.", "Creates a share link for a file/folder\\."),
		i18n.Pick(lang, "• `/share <nama\\>` ─ Buat link berbagi", "• `/share <name\\>` ─ Create a share link"),
		"`/share movie\\.mp4`\n`/share SharedFolder`",
		"",
	)
}

func GetHelpFind(lang string) string {
	return service.HelpDetailMessage(lang,
		"🔍 FIND",
		i18n.Pick(lang, "Mencari file di cloud storage, termasuk di subfolder\\.", "Searches the cloud storage, including subfolders\\."),
		i18n.Pick(lang, "• `/find <kata kunci\\>` ─ Cari file", "• `/find <keyword\\>` ─ Search for files"),
		i18n.Pick(lang, "`/find movie`\n`/find \\.mp4` ─ Cari semua MP4", "`/find movie`\n`/find \\.mp4` ─ All MP4 files"),
		"",
	)
}

func GetHelpExtractAudio(lang string) string {
	return service.HelpDetailMessage(lang,
		"🎵 EXTRACT AUDIO",
		i18n.Pick(lang, "Mengekstrak audio dari file video\\.", "Extracts the audio of a video\\."),
		i18n.Pick(lang, "• Reply ke video dengan `/extractaudio`\n\n📋 *FORMAT HASIL*\nMP3", "• Reply to a video with `/extractaudio`\n\n📋 *OUTPUT*\nMP3"),
		i18n.Pick(lang, "Reply ke video lalu ketik `/extractaudio`", "Reply to a video and type `/extractaudio`"),
		"",
	)
}

func GetHelpCompress(lang string) string {
	return service.HelpDetailMessage(lang,
		"🗜️ COMPRESS",
		i18n.Pick(lang, "Mengkompresi ukuran file video dengan FFmpeg\\.", "Makes a video file smaller with FFmpeg\\."),
		i18n.Pick(lang, "• Reply ke video dengan `/compress [low|medium|high]`\n\n✨ *FITUR*\n• low: file paling kecil\n• high: kualitas paling baik", "• Reply to a video with `/compress [low|medium|high]`\n\n✨ *FEATURES*\n• low: smallest file\n• high: best quality"),
		i18n.Pick(lang, "`/compress` \\(bawaan: medium\\)\n`/compress high` \\(kualitas lebih baik\\)", "`/compress` \\(default: medium\\)\n`/compress high` \\(better quality\\)"),
		"",
	)
}

func GetHelpThumbnail(lang string) string {
	return service.HelpDetailMessage(lang,
		"🖼️ THUMBNAIL",
		i18n.Pick(lang, "Membuat thumbnail dari video pada detik tertentu\\.", "Creates a thumbnail from a moment in a video\\."),
		i18n.Pick(lang, "• Reply ke video dengan `/thumbnail [HH:MM:SS]`\n\n✨ *FITUR*\n• Bawaan: detik ke\\-5", "• Reply to a video with `/thumbnail [HH:MM:SS]`\n\n✨ *FEATURES*\n• Default: second 5"),
		i18n.Pick(lang, "`/thumbnail` ─ Detik ke\\-5\n`/thumbnail 00:01:30` ─ Menit 1 detik 30", "`/thumbnail` ─ Second 5\n`/thumbnail 00:01:30` ─ Minute 1, second 30"),
		"",
	)
}

func GetHelpScreenshots(lang string) string {
	return service.HelpDetailMessage(lang,
		"📸 SCREENSHOTS",
		i18n.Pick(lang, "Membuat beberapa screenshot dari video secara otomatis\\.", "Takes several screenshots of a video automatically\\."),
		i18n.Pick(lang, "• Reply ke video dengan `/screenshots [jumlah]`\n\n✨ *FITUR*\n• 1 sampai 10 screenshot", "• Reply to a video with `/screenshots [count]`\n\n✨ *FEATURES*\n• 1 to 10 screenshots"),
		i18n.Pick(lang, "`/screenshots` ─ 4 screenshot\n`/screenshots 10` ─ Maksimum", "`/screenshots` ─ 4 screenshots\n`/screenshots 10` ─ Maximum"),
		"",
	)
}

func GetHelpSubtitle(lang string) string {
	return service.HelpDetailMessage(lang,
		"💬 SOFT-SUB (SUBTITLE)",
		i18n.Pick(lang, "Menambahkan subtitle ke video sebagai trek terpisah \\(soft\\-sub\\)\\.\nSubtitle bisa dimatikan saat menonton\\.", "Adds a subtitle track to a video \\(soft\\-sub\\)\\.\nThe subtitle can be switched off while watching\\."),
		i18n.Pick(lang, "1\\. Reply ke video dengan mengirim file subtitle \\(\\.srt/\\.ass/\\.vtt\\)\n2\\. Isi caption file itu dengan `/subtitle`", "1\\. Reply to a video with a subtitle file \\(\\.srt/\\.ass/\\.vtt\\)\n2\\. Use `/subtitle` as the caption of that file"),
		i18n.Pick(lang, "Kirim `film\\.srt` sebagai reply ke video, caption `/subtitle`", "Send `film\\.srt` as a reply to a video, with the caption `/subtitle`"),
		"",
	)
}

func GetHelpHardsub(lang string) string {
	return service.HelpDetailMessage(lang,
		"🔥 HARD-SUB (BURN SUBTITLE)",
		i18n.Pick(lang, "Membakar subtitle permanen ke dalam gambar video \\(Hard\\-sub\\)\\.\nSubtitle akan menempel selamanya di video dan tidak bisa dimatikan\\.", "Burns a subtitle into the picture of a video \\(hard\\-sub\\)\\.\nThe subtitle can never be switched off\\."),
		i18n.Pick(lang, "1\\. Reply ke video dengan mengirim file subtitle \\(\\.srt/\\.ssa/\\.ass\\)\n2\\. Isi caption file itu dengan `/hardsub`", "1\\. Reply to a video with a subtitle file \\(\\.srt/\\.ssa/\\.ass\\)\n2\\. Use `/hardsub` as the caption of that file"),
		i18n.Pick(lang, "Kirim `film\\.srt` sebagai reply ke video, caption `/hardsub`", "Send `film\\.srt` as a reply to a video, with the caption `/hardsub`"),
		i18n.Pick(lang, "⚠️ *INFO:* Proses ini memakan waktu lama karena bot harus melakukan re\\-encoding video\\.", "⚠️ *INFO:* This takes a long time because the whole video has to be encoded again\\."),
	)
}

func GetHelpRescale(lang string) string {
	return service.HelpDetailMessage(lang,
		"📐 RESCALE (TRANSCODE)",
		i18n.Pick(lang, "Mengubah resolusi video\\.", "Changes the resolution of a video\\."),
		i18n.Pick(lang, "• Reply ke video dengan `/rescale <preset|WxH\\>`\n\n🏷️ *PRESET*\n`4k`, `2k`, `1080p`, `720p`, `480p`, `360p`", "• Reply to a video with `/rescale <preset|WxH\\>`\n\n🏷️ *PRESETS*\n`4k`, `2k`, `1080p`, `720p`, `480p`, `360p`"),
		i18n.Pick(lang, "Reply ke video dengan `/rescale 720p` atau `/rescale 1280x720`", "Reply to a video with `/rescale 720p` or `/rescale 1280x720`"),
		"",
	)
}

func GetHelpConvert(lang string) string {
	return service.HelpDetailMessage(lang,
		"🔄 CONVERT",
		i18n.Pick(lang, "Mengubah format file video/audio tanpa mengurangi kualitas video\\.", "Converts a video/audio file without losing video quality\\."),
		i18n.Pick(lang, "• Reply ke file dengan `/convert <format\\>`\n\n📋 *FORMAT*\nmp4, mkv, avi, mov, webm, mp3, aac, flac, wav", "• Reply to a file with `/convert <format\\>`\n\n📋 *FORMATS*\nmp4, mkv, avi, mov, webm, mp3, aac, flac, wav"),
		"`/convert mp4`\n`/convert mp3`",
		"",
	)
}

func GetHelpMediaInfo(lang string) string {
	return service.HelpDetailMessage(lang,
		"ℹ️ MEDIA INFO",
		i18n.Pick(lang, "Melihat informasi detail teknis file media menggunakan ffprobe\\.", "Shows the technical details of a media file\\."),
		i18n.Pick(lang, "• Reply ke file dengan `/mediainfo`\n\n📋 *INFO*\nCodec, resolusi, bitrate, durasi", "• Reply to a file with `/mediainfo`\n\n📋 *INFO*\nCodec, resolution, bitrate, duration"),
		i18n.Pick(lang, "Reply ke video lalu ketik `/mediainfo`", "Reply to a video and type `/mediainfo`"),
		"",
	)
}

func GetHelpCancel(lang string) string {
	return service.HelpDetailMessage(lang,
		"❌ CANCEL",
		i18n.Pick(lang, "Membatalkan task tertentu\\.", "Cancels one task\\."),
		i18n.Pick(lang, "• `/cancel` atau `/c` <task\\_id\\> ─ Batalkan task\n• Klik perintah /cancel di status", "• `/cancel` or `/c` <task\\_id\\> ─ Cancel a task\n• Press the /cancel command in the status"),
		"`/cancel abc123`",
		i18n.Pick(lang, "💡 *TIP:* Lihat task ID dengan `/status`", "💡 *TIP:* `/status` shows the task IDs"),
	)
}

func GetHelpCancelAll(lang string) string {
	return service.HelpDetailMessage(lang,
		"🚫 CANCEL ALL",
		i18n.Pick(lang, "Membatalkan SEMUA task yang sedang berjalan\\.", "Cancels ALL running tasks\\."),
		i18n.Pick(lang, "• `/cancelall` ─ Batalkan semua task", "• `/cancelall` ─ Cancel all tasks"),
		"`/cancelall`",
		i18n.Pick(lang, "⚠️ Semua download/upload aktif akan dihentikan\\!", "⚠️ All active downloads/uploads will be stopped\\!"),
	)
}

func GetHelpStorages(lang string) string {
	return service.HelpDetailMessage(lang,
		"📋 STORAGES",
		i18n.Pick(lang, "Melihat daftar cloud storage yang tersedia\\.", "Lists the available cloud storages\\."),
		i18n.Pick(lang, "• `/storages` ─ Lihat semua storage", "• `/storages` ─ Show all storages"),
		"`/storages`",
		"",
	)
}

func GetHelpSetStorage(lang string) string {
	return service.HelpDetailMessage(lang,
		"⚙️ SET STORAGE",
		i18n.Pick(lang, "Mengatur storage aktif untuk proses Mirror/Clone\\.", "Sets the storage used by Mirror/Clone\\."),
		i18n.Pick(lang, "• `/setstorage <nama:/folder\\>` ─ Set storage", "• `/setstorage <name:/folder\\>` ─ Set the storage"),
		"`/setstorage gdrive:/MirrorBot`",
		"",
	)
}

func GetHelpAuthorize(lang string) string {
	return service.HelpDetailMessage(lang,
		"✅ AUTHORIZE",
		i18n.Pick(lang, "Menambahkan user baru yang diizinkan menggunakan bot\\.", "Gives a user access to the bot\\."),
		i18n.Pick(lang, "• `/authorize <user\\_id\\> [nama]` ─ Tambah user\n• Reply ke user dengan `/authorize`", "• `/authorize <user\\_id\\> [name]` ─ Add a user\n• Reply to a user with `/authorize`"),
		"`/authorize 123456789 Zee`",
		"",
	)
}

func GetHelpUnauthorize(lang string) string {
	return service.HelpDetailMessage(lang,
		"❌ UNAUTHORIZE",
		i18n.Pick(lang, "Menghapus akses user dari bot\\.", "Takes away a user's access to the bot\\."),
		i18n.Pick(lang, "• `/unauthorize <user\\_id\\>` ─ Hapus akses", "• `/unauthorize <user\\_id\\>` ─ Remove access"),
		"`/unauthorize 123456789`",
		"",
	)
}

func GetHelpUsers(lang string) string {
	return service.HelpDetailMessage(lang,
		"👥 USERS",
		i18n.Pick(lang, "Melihat daftar semua user yang terdaftar di database\\.", "Lists all users in the database\\."),
		i18n.Pick(lang, "• `/users` ─ Lihat semua user", "• `/users` ─ Show all users"),
		"`/users`",
		"",
	)
}

func GetHelpSetAlertChannel(lang string) string {
	return service.HelpDetailMessage(lang,
		"🚨 SET ALERT CHANNEL",
		i18n.Pick(lang, "Mengatur channel untuk peringatan penting, misalnya disk hampir penuh\\.", "Sets the channel for important alerts, such as a disk that is almost full\\."),
		"• `/setalertchannel <channel\\_id\\>`",
		"`/setalertchannel \\-1001234567890`",
		"",
	)
}

func GetHelpSettings(lang string) string {
	return service.HelpDetailMessage(lang,
		"⚙️ SETTINGS",
		i18n.Pick(lang, "Mengatur preferensi dan konfigurasi bot\\.", "Changes the preferences of the bot\\."),
		i18n.Pick(lang, "• `/settings` ─ Buka menu pengaturan\n\n📋 *OPSI*\n• Hapus pesan otomatis\n• Mode bawaan\n• Kualitas YT\\-DLP\n• Bahasa", "• `/settings` ─ Open the settings menu\n\n📋 *OPTIONS*\n• Delete messages automatically\n• Default mode\n• YT\\-DLP quality\n• Language"),
		"`/settings`",
		"",
	)
}

func GenerateAllCommandsHelp(lang string, commands []HelpCommandEntry) string {
	if len(commands) == 0 {
		return service.ProfessionalMessage(i18n.Pick(lang, "SEMUA PERINTAH", "ALL COMMANDS"), i18n.Pick(lang, "📋 *DAFTAR SELURUH PERINTAH BOT*\n\nTidak ada command yang terdaftar\\.", "📋 *ALL COMMANDS OF THE BOT*\n\nNo commands are registered\\."))
	}

	byCategory := make(map[string][]HelpCommandEntry)
	for _, cmd := range commands {
		byCategory[cmd.Category] = append(byCategory[cmd.Category], cmd)
	}

	for cat := range byCategory {
		sort.Slice(byCategory[cat], func(i, j int) bool {
			return byCategory[cat][i].Name < byCategory[cat][j].Name
		})
	}

	var sb strings.Builder
	sb.WriteString(i18n.Pick(lang, "📋 *DAFTAR SELURUH PERINTAH BOT*\n", "📋 *ALL COMMANDS OF THE BOT*\n"))

	for _, cat := range helpCategories {
		cmds := byCategory[cat.key]
		if len(cmds) == 0 {
			continue
		}
		sb.WriteString("\n")
		sb.WriteString(cat.title.In(lang))
		sb.WriteString("\n")
		for _, cmd := range cmds {
			sb.WriteString("• `/")
			sb.WriteString(cmd.Name)
			sb.WriteString("`")
			if len(cmd.Aliases) > 0 {
				sb.WriteString(" \\(")
				for i, alias := range cmd.Aliases {
					if i > 0 {
						sb.WriteString(", ")
					}
					sb.WriteString("/")
					sb.WriteString(alias)
				}
				sb.WriteString("\\)")
			}
			sb.WriteString(" ─ ")
			sb.WriteString(utils.EscapeMarkdownV2(cmd.Description.In(lang)))
			sb.WriteString("\n")
		}
	}

	return service.ProfessionalMessage(i18n.Pick(lang, "SEMUA PERINTAH", "ALL COMMANDS"), sb.String())
}

func GetHelpNotify(lang string) string {
	return service.HelpDetailMessage(lang,
		"🔔 NOTIFY",
		i18n.Pick(lang, "Mendaftarkan URL webhook untuk notifikasi otomatis saat task selesai atau gagal\\.", "Registers a webhook URL that is called when a task completes or fails\\."),
		i18n.Pick(lang, "`/notify <webhook_url>` ─ Daftarkan webhook", "`/notify <webhook_url>` ─ Register a webhook"),
		i18n.Pick(lang, "`/notify off` ─ Hapus webhook", "`/notify off` ─ Remove the webhook"),
		"",
	)
}

func GetHelpSchedule(lang string) string {
	return service.HelpDetailMessage(lang,
		"📅 SCHEDULE",
		i18n.Pick(lang, "Menjalankan task pada jam tertentu\\.", "Runs a task at a given time\\."),
		i18n.Pick(lang, "`/schedule <jenis> <HH:MM> <url> [nama]`\n\nJenis: mirror, zip, unzip, mp3, audio, video", "`/schedule <type> <HH:MM> <url> [name]`\n\nType: mirror, zip, unzip, mp3, audio, video"),
		"`/schedule mirror 02:00 https://example.com/file.zip`",
		"",
	)
}

func GetHelpLang(lang string) string {
	return service.HelpDetailMessage(lang,
		"🌐 LANGUAGE",
		i18n.Pick(lang, "Mengganti bahasa bot untuk Anda sendiri\\.", "Changes the language of the bot for you only\\."),
		i18n.Pick(lang, "`/lang` ─ Pilih bahasa lewat tombol", "`/lang` ─ Choose the language with a button"),
		"`/lang`",
		"",
	)
}

func GetHelpJoin(lang string) string {
	return service.HelpDetailMessage(lang,
		"📢 JOIN",
		i18n.Pick(lang, "Memasukkan userbot ke channel privat supaya filenya bisa diunduh\\. Hanya untuk Owner\\.", "Lets the userbot join a private channel, so its files can be downloaded\\. Owner only\\."),
		i18n.Pick(lang, "`/join <link invite>`", "`/join <invite link>`"),
		"`/join https://t.me/+AbCdEf123`",
		"",
	)
}

func GetHelpRemoveUser(lang string) string {
	return service.HelpDetailMessage(lang,
		"🗑️ REMOVE USER",
		i18n.Pick(lang, "Menghapus user dari database, termasuk jadwalnya yang belum jalan\\.", "Removes a user from the database, along with their pending schedules\\."),
		i18n.Pick(lang, "`/removeuser <user_id>` atau reply ke user", "`/removeuser <user_id>` or reply to a user"),
		"`/removeuser 123456789`",
		"",
	)
}

func GetHelpSetRole(lang string) string {
	return service.HelpDetailMessage(lang,
		"👤 SET ROLE",
		i18n.Pick(lang, "Mengubah role user\\.", "Changes the role of a user\\."),
		i18n.Pick(lang, "`/setrole <user_id> <role>` atau reply ke user\n\nRole: admin, authorized, user", "`/setrole <user_id> <role>` or reply to a user\n\nRole: admin, authorized, user"),
		"`/setrole 123456789 admin`",
		"",
	)
}

func GetHelpSetLimit(lang string) string {
	return service.HelpDetailMessage(lang,
		"📏 SET LIMIT",
		i18n.Pick(lang, "Mengatur batas harian user\\. Gunakan \\-1 untuk tanpa batas\\.", "Sets the daily limits of a user\\. Use \\-1 for no limit\\."),
		i18n.Pick(lang, "`/setlimit <user_id> <jumlah task> <bandwidth>`", "`/setlimit <user_id> <tasks> <bandwidth>`"),
		"`/setlimit 123456789 10 50GB`",
		"",
	)
}

func GetHelpSetExpire(lang string) string {
	return service.HelpDetailMessage(lang,
		"⏰ SET EXPIRE",
		i18n.Pick(lang, "Mengatur masa aktif user dalam hari\\. Gunakan \\-1 untuk tanpa batas\\.", "Sets how many days a user has access\\. Use \\-1 for no limit\\."),
		i18n.Pick(lang, "`/setexpire <user_id> <hari>`", "`/setexpire <user_id> <days>`"),
		"`/setexpire 123456789 30`",
		"",
	)
}
