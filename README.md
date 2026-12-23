<div align="center">

# 🚀 Zee-Mirror

### High-Performance Telegram Mirror & Leech Bot

*Download anything. Upload anywhere. Control everything.*

<br>

[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=for-the-badge&logo=go&logoColor=white)](https://go.dev)
[![Docker](https://img.shields.io/badge/Docker-Ready-2496ED?style=for-the-badge&logo=docker&logoColor=white)](https://docker.com)
[![SQLite](https://img.shields.io/badge/SQLite-Embedded-003B57?style=for-the-badge&logo=sqlite&logoColor=white)](https://sqlite.org)
[![Prometheus](https://img.shields.io/badge/Prometheus-Metrics-E6522C?style=for-the-badge&logo=prometheus&logoColor=white)](https://prometheus.io)
[![License](https://img.shields.io/badge/License-MIT-green?style=for-the-badge)](LICENSE)

<br>

[🚀 Quick Start](#-quick-start) •
[✨ Features](#-features-at-a-glance) •
[📖 Commands](#-bot-commands) •
[🌐 Dashboard](#-web-dashboard) •
[📡 API](#-rest-api) •
[🤝 Contributing](#-contributing)

<br>

</div>

---

## 💡 Why Zee-Mirror?

<table>
<tr>
<td width="50%">

### 🏎️ Built for Speed
Written in **Go** — compiles to a single binary with goroutine-powered concurrency. Handles dozens of simultaneous tasks with minimal memory footprint.

### 🧩 All-in-One Solution
Mirror, leech, torrent, video download, media processing, file management, analytics — everything in one bot. No need for multiple tools.

### 🛡️ Production Ready
Role-based access control, daily task/bandwidth limits, health checks, Prometheus metrics, structured logging, task recovery, and graceful shutdown. Built for real-world 24/7 operation.

</td>
<td width="50%">

### 🌐 Lightweight Web Dashboard
A single static page with live task progress over WebSocket. No Node build, no npm, runs fine on a low-spec VPS. Everything else is managed from the Telegram bot.

### 📦 Zero-Config Deploy
Multi-stage Docker build bundles everything — aria2, yt-dlp, rclone, ffmpeg, 7zz, Local Bot API. One command to deploy, fully operational.

### 🔌 Extensible Storage
Google Drive, OneDrive, Mega, S3, Dropbox, and **40+ cloud providers** via rclone. Switch destinations on the fly, manage multiple remotes simultaneously.

</td>
</tr>
</table>

<br>

---

## ✨ Features at a Glance

<div align="center">

| | Feature | Description |
|:---:|---------|-------------|
| 📥 | **Mirror / Leech** | Download from HTTP/HTTPS/FTP and upload to any cloud storage |
| 🧲 | **Torrent Engine** | Magnet links & `.torrent` files with per-file selective download |
| 🎬 | **Video Downloader** | yt-dlp integration — YouTube + 1000 sites with quality picker UI |
| 🤖 | **Userbot (MTProto)** | Download from private Telegram channels & groups via [gotd](https://github.com/gotd/td) |
| ⚔️ | **Viking Upload** | Upload to Viking File storage with optional account binding |
| 🔄 | **Cloud Clone** | Server-side copy between any two cloud remotes via rclone |
| 📋 | **Batch Downloads** | Queue multiple URLs in a single command |
| 🗜️ | **Archive Operations** | Zip/Unzip with password protection powered by 7zz |
| 🎵 | **Media Processing** | Extract audio, compress video, burn subtitles, rescale, convert formats |
| 📂 | **Drive File Manager** | Browse, create, delete, move, search, and share files on Google Drive |
| 💾 | **Multi Storage** | Switch between multiple configured cloud remotes instantly |
| 📊 | **Live Progress** | Real-time progress bars that refresh every few seconds |
| 🔄 | **Task Recovery** | Checkpoint-based auto-recovery for interrupted tasks after restart |
| 🚫 | **Duplicate Prevention** | Configurable detection to block duplicate URL downloads |
| 👥 | **User Management** | Roles (owner/admin/user), per-user limits, access expiration |
| 📈 | **Analytics** | Daily, weekly, monthly, and per-user statistics via `/stats` |
| 🖥️ | **System Monitor** | CPU, RAM, Disk metrics with custom Telegram alert channels |
| 📡 | **Prometheus Metrics** | Export all metrics to Grafana or external monitoring systems |
| 🏥 | **Health Checks** | Automated Docker health check + `/health` command |
| 📢 | **Channel Logging** | Forward activity logs and alerts to dedicated Telegram channels |
| 🔍 | **Torrent Search** | Search for torrents by keyword directly from Telegram |
| 🌐 | **Speed Test** | Built-in network speed testing via `/speed` command |
| 🌍 | **Internationalization** | User-selectable interface language (i18n support) |
| 📁 | **Smart Organization** | Auto-organize files into categories (Movies, Music, etc.) |
| 🌐 | **Web Dashboard** | Lightweight single-page view: live tasks, system stats, cancel and add mirror task |

</div>

<br>

---

## 🛠️ Tech Stack

<details open>
<summary><b>🔧 Backend — Go 1.26+</b></summary>
<br>

| Package | Purpose |
|---------|---------|
| [`go-telegram-bot-api/v5`](https://github.com/go-telegram-bot-api/telegram-bot-api) | Telegram Bot API client for handling messages, callbacks, and media |
| [`gotd/td`](https://github.com/gotd/td) | Native MTProto implementation for Userbot features (private channels) |
| [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite) | Pure Go SQLite driver — no CGO required, zero external dependencies |
| [`golang-migrate/v4`](https://github.com/golang-migrate/migrate) | Database schema migrations with versioned SQL files |
| [`gopsutil/v3`](https://github.com/shirou/gopsutil) | Cross-platform system metrics (CPU, RAM, Disk, Host info) |
| [`prometheus/client_golang`](https://github.com/prometheus/client_golang) | Prometheus metrics export for Grafana integration |
| [`gorilla/websocket`](https://github.com/gorilla/websocket) | WebSocket hub for pushing real-time updates to the dashboard |
| [`joho/godotenv`](https://github.com/joho/godotenv) | `.env` file loading for local development |
| [`google/uuid`](https://github.com/google/uuid) | Unique task ID generation |
| [`PuerkitoBio/goquery`](https://github.com/PuerkitoBio/goquery) | HTML parsing for torrent search scraping |
| [`getsentry/sentry-go`](https://github.com/getsentry/sentry-go) | Error tracking and crash reporting |
| [`golang-jwt/jwt/v5`](https://github.com/golang-jwt/jwt) | JWT authentication for dashboard API sessions |
| [`jackc/pgx/v5`](https://github.com/jackc/pgx) | PostgreSQL driver — optional alternative to SQLite |
| [`wcharczuk/go-chart/v2`](https://github.com/wcharczuk/go-chart) | Chart image generation for statistics |
| [`natefinch/lumberjack.v2`](https://github.com/natefinch/lumberjack) | Log file rotation |
| [`stretchr/testify`](https://github.com/stretchr/testify) | Test assertions and mocking |
| `log/slog` *(stdlib)* | Structured logging with configurable levels |
| `golang.org/x/time` | Rate limiting for API requests |

</details>

<details>
<summary><b>⚙️ External Tools (Bundled in Docker Image)</b></summary>
<br>

| Tool | Version | Purpose |
|------|---------|---------|
| [aria2c](https://aria2.github.io) | Latest | Multi-connection download engine for HTTP/HTTPS/FTP/BitTorrent with segmented transfer |
| [yt-dlp](https://github.com/yt-dlp/yt-dlp) | Pinned in `requirements.txt` | Video/audio downloader supporting YouTube + 1000 websites |
| [rclone](https://rclone.org) | Latest | Cloud storage transfer and management for 40+ providers |
| [ffmpeg](https://ffmpeg.org) | Latest | Media processing — video compression, audio extraction, format conversion, subtitle operations |
| [7zz (7-Zip)](https://7-zip.org) | Latest | High-performance archive compression and extraction (zip, 7z, tar…). It cannot open `.rar` files |
| [Local Bot API](https://github.com/aiogram/telegram-bot-api) | Pinned in `docker-compose.yml` | Self-hosted Telegram Bot API server for handling files larger than 2GB |
| [speedtest-cli](https://github.com/sivel/speedtest-cli) | Pinned in `requirements.txt` | Network bandwidth testing |
| [Python 3](https://python.org) | Alpine | Runtime for yt-dlp and speedtest-cli |
| [Node.js](https://nodejs.org) | Alpine | JavaScript runtime used by yt-dlp for some extractors |

</details>

<br>

---

## 📋 Prerequisites

> **💡 You only need Docker installed.** All tools (aria2, yt-dlp, rclone, ffmpeg, 7zz) are bundled inside the container image.

| Requirement | Where to get it |
|-------------|-----------------|
| Docker & Docker Compose | [Install Docker](https://docs.docker.com/get-docker/) |
| Telegram Bot Token | Create a bot via [@BotFather](https://t.me/BotFather) on Telegram |
| Telegram API ID & Hash | Register at [my.telegram.org](https://my.telegram.org) → API Development Tools |
| Rclone remote configured | [Rclone Setup Guide](https://rclone.org/docs/) — run `rclone config` to set up a remote |
| Your Telegram User ID | Send `/start` to [@userinfobot](https://t.me/userinfobot) to find your numeric ID |

<br>

---

## 🚀 Quick Start

> **From zero to running in under 5 minutes.**

### Step 1 — Clone the Repository

```bash
git clone https://github.com/ifauzeee/Zee-Mirror.git
cd Zee-Mirror
```

### Step 2 — Configure Environment Variables

```bash
cp .env.example .env
```

Open `.env` in your editor and fill in the **required** values:

```env
# ─── REQUIRED ──────────────────────────────────────────
BOT_TOKEN=your_bot_token_here           # From @BotFather
OWNER_ID=your_telegram_user_id          # Your numeric Telegram ID
TELEGRAM_API_ID=your_api_id             # From my.telegram.org
TELEGRAM_API_HASH=your_api_hash         # From my.telegram.org

# ─── RECOMMENDED ───────────────────────────────────────
RCLONE_DEST=gdrive:/Zee-Mirror          # Default upload destination
WEB_DASHBOARD_TOKEN=your_secure_pass    # Dashboard login password
```

> 📝 See the [Full Configuration Reference](#%EF%B8%8F-configuration-reference) for all available variables.

### Step 3 — Set Up Rclone

Place your `rclone.conf` file in the `config/` directory:

```bash
mkdir -p config
cp ~/.config/rclone/rclone.conf config/rclone.conf
```

> 💡 **Don't have rclone configured yet?** Run `rclone config` to create a remote interactively, then copy the generated config file.

### Step 4 — Deploy with Docker

```bash
docker compose up -d --build
```

Monitor the startup logs:

```bash
docker compose logs -f --no-log-prefix zee-mirror
```

✅ **Success!** You should see the Zee-Mirror banner and `Authorized on account @YourBotName`.

### Step 5 — Start Using the Bot

Open your bot on Telegram → Send **`/start`** → The main dashboard appears → You're live! 🎉

<br>

<details>
<summary><b>🤖 Optional: Set Up Userbot (Download from Private Channels)</b></summary>
<br>

If you want the bot to download files from **private channels** or **join groups** via invite links, you need to set up the Userbot feature.

A built-in interactive tool generates the required Telegram session string:

```bash
go run cmd/session-gen/main.go
```

**The wizard will:**

1. Read `APP_ID` and `APP_HASH` from your `.env` file (or prompt you to enter them)
2. Connect to Telegram and request your phone number
3. Send a login code to your Telegram app
4. Ask for 2FA password (if enabled)
5. Generate a base64-encoded session string
6. **Automatically update your `.env` file** with `APP_ID`, `APP_HASH`, and `USER_SESSION_STRING`

After running the tool, restart your bot for the changes to take effect:

```bash
docker compose down && docker compose up -d --build
```

> ⚠️ **Security Warning:** The session string grants **full access** to your Telegram account. Never share it publicly.

</details>

<details>
<summary><b>🖥️ Optional: Deploy Without Docker (Bare Metal)</b></summary>
<br>

**System Requirements:**
- Go 1.26+
- aria2c, yt-dlp, rclone, ffmpeg, 7zz installed on the system
- SQLite (built into Go driver, no separate install needed)

```bash
# 1. Build the Go binary
go mod download
go build -o zee-mirror ./cmd/zee-mirror

# 2. Serve the dashboard: the server reads ./dist, so copy the static page there
mkdir -p dist && cp web/index.html dist/

# 3. Run
./zee-mirror
```

The binary reads configuration from `.env` in the current directory. Make sure `migrations/` folder is present for database auto-migration.

</details>

<br>

---

## ⚙️ Configuration Reference

All configuration is managed through environment variables in the `.env` file.

<details open>
<summary><b>🔴 Required Settings</b></summary>
<br>

| Variable | Description |
|----------|-------------|
| `BOT_TOKEN` | Telegram Bot API token obtained from [@BotFather](https://t.me/BotFather) |
| `OWNER_ID` | Telegram User ID of the bot owner (numeric). The owner has full admin privileges |
| `TELEGRAM_API_ID` | API ID from [my.telegram.org](https://my.telegram.org). Required for Local Bot API (>2GB files) |
| `TELEGRAM_API_HASH` | API Hash from [my.telegram.org](https://my.telegram.org). Required for Local Bot API (>2GB files) |

</details>

<details>
<summary><b>🌐 Dashboard & Networking</b></summary>
<br>

| Variable | Default | Description |
|----------|---------|-------------|
| `DASHBOARD_PORT` | `80` | Port of the web dashboard on the server. Only reachable from the server itself, see [Accessing the Dashboard](#accessing-the-dashboard) |
| `WEB_DASHBOARD_TOKEN` | (required) | Password for dashboard login. The bot refuses to start if it is empty or the old default `zee-mirror-secret` |
| `TRUST_PROXY_HEADERS` | `false` | Set `true` only behind a trusted reverse proxy. Then the client IP comes from `X-Forwarded-For` / `X-Real-IP` for rate limiting and audit logs. Left `false`, those headers are ignored so they cannot be forged |

</details>

<details>
<summary><b>📂 Storage & Download Paths</b></summary>
<br>

| Variable | Default | Description |
|----------|---------|-------------|
| `RCLONE_DEST` | `gdrive:/MirrorBot` | Default rclone upload destination. Format: `remote_name:/path` |
| `INDEX_URL` | — | Google Drive index worker URL for generating direct download links. Format: `https://your-index.workers.dev` |
| `DOWNLOAD_DIR` | `/app/downloads` | Internal download directory inside the container |
| `CONFIG_DIR` | `/app/config` | Internal config directory inside the container |
| `VIKING_USER_HASH` | — | Viking File user hash for authenticated uploads. Leave empty for anonymous |

</details>

<details>
<summary><b>⚙️ Bot Behavior</b></summary>
<br>

| Variable | Default | Description |
|----------|---------|-------------|
| `AUTHORIZED_USERS` | — | Comma-separated list of Telegram User IDs allowed to use the bot (in addition to the owner). Applied once when an ID is added; later changes made through the bot are kept |
| `MAX_CONCURRENT_DOWNLOADS` | `3` | Maximum number of downloads running simultaneously. Increase for faster servers |
| `STOP_DUPLICATE` | `false` | When `true`, prevents downloading the same URL if it's already being processed |
| `DEFAULT_MAX_DAILY_TASKS` | `-1` | Maximum tasks per user per day. `-1` = unlimited |
| `DEFAULT_MAX_DAILY_BANDWIDTH` | `-1` | Maximum download bandwidth per user per day. Accepts human-readable values like `10GB`. `-1` = unlimited |
| `SMART_AUTO_ORGANIZATION` | `false` | When `true`, auto-organizes uploaded files into categories (Movies, Music, Documents, etc.) |
| `MAX_RETRIES` | `3` | Number of retry attempts for failed download/upload operations |
| `MEMORY_LIMIT` | `4g` | Most memory the bot container may use. Only used by Docker Compose |

</details>

<details>
<summary><b>📝 Logging & Debug</b></summary>
<br>

| Variable | Default | Description |
|----------|---------|-------------|
| `LOG_LEVEL` | `info` | Logging verbosity. Options: `debug`, `info`, `warn`, `error` |
| `LOG_FORMAT` | `text` | Log output format: `text` or `json` |
| `TZ` | `Asia/Jakarta` | Timezone for log timestamps, scheduled tasks, and statistics |

Log output is written to both **stdout** and the file `config/zee-mirror.log` simultaneously.

</details>

<details>
<summary><b>🌍 Environment & Deployment</b></summary>
<br>

| Variable | Default | Description |
|----------|---------|-------------|
| `APP_ENV` | — | Environment name (`development`, `staging`, `production`). Informational only, it no longer changes startup checks |
| `APP_RELEASE` | — | Release version tag, forwarded to Sentry for release tracking |
| `SENTRY_DSN` | — | Sentry DSN for error tracking and crash reporting. Leave empty to disable |

</details>

<details>
<summary><b>🗄️ Database</b></summary>
<br>

| Variable | Default | Description |
|----------|---------|-------------|
| `DB_DRIVER` | `sqlite` | Database driver: `sqlite` or `postgres` |
| `DATABASE_URL` | — | PostgreSQL connection string (required when `DB_DRIVER=postgres`) |
| `ENCRYPTION_KEY` | — | 32-byte hex key. Values in `.env` prefixed with `enc:` are AES-decrypted at load (tokens, session strings) |
| `AUTO_CLEANUP_DAYS` | `30` | Days before old completed tasks are cleaned up |

</details>

<details>
<summary><b>🌐 Webhook Mode</b></summary>
<br>

| Variable | Default | Description |
|----------|---------|-------------|
| `USE_WEBHOOK` | `false` | `true` = webhook mode (requires public HTTPS), `false` = long polling. Falls back to polling automatically if webhook setup fails |
| `WEBHOOK_URL` | — | Public HTTPS URL for Telegram webhooks (required when `USE_WEBHOOK=true`) |
| `WEBHOOK_SECRET` | — | Secret token used to verify incoming Telegram webhook requests |

</details>

<details>
<summary><b>⚡ Rclone Tuning</b></summary>
<br>

| Variable | Default | Description |
|----------|---------|-------------|
| `RCLONE_TRANSFERS` | `10` | Parallel file transfer threads per upload |
| `RCLONE_CHECKERS` | `20` | Background verification checkers |
| `RCLONE_DRIVE_CHUNK_SIZE` | `256M` | Upload chunk size for Google Drive |
| `RCLONE_BUFFER_SIZE` | `128M` | In-memory buffer per transfer |
| `RCLONE_PACER_MIN_SLEEP` | `10ms` | Minimum delay between rclone API calls |
| `RCLONE_PACER_BURST` | `200` | Maximum API calls allowed in a burst |
| `RCLONE_LOG_LEVEL` | `NOTICE` | Rclone log verbosity |

</details>

<details>
<summary><b>🤖 Userbot / MTProto (Optional)</b></summary>
<br>

| Variable | Description |
|----------|-------------|
| `APP_ID` | Telegram MTProto application ID. Can be the same as `TELEGRAM_API_ID` |
| `APP_HASH` | Telegram MTProto application hash. Can be the same as `TELEGRAM_API_HASH` |
| `USER_SESSION_STRING` | Base64-encoded Telegram session. Generate with `go run cmd/session-gen/main.go` |

> When all three are set, the bot can download files from private channels/groups and join groups via `/join` command.

</details>

<details>
<summary><b>🐳 Docker Compose Services</b></summary>
<br>

The `docker-compose.yml` defines two services:

| Service | Image | Purpose |
|---------|-------|---------|
| `telegram-bot-api` | `aiogram/telegram-bot-api` | Self-hosted Telegram Bot API server. Enables file downloads >2GB and faster local file handling |
| `zee-mirror` | Built from `Dockerfile` | The main bot application. Depends on `telegram-bot-api` |

Both services share a Docker network (`zee-network`) and a named volume (`downloads`) for file storage.

**Container security:**
- `no-new-privileges` security option enabled
- Log rotation: max 10MB per file, 3 files retained
- Health check: every 30s against `/api/health`
- Automatic restart on failure (`unless-stopped`)
- The bot starts after the Bot API server answers
- Memory limits: `MEMORY_LIMIT` for the bot (default 4 GB), 1 GB for the Bot API server
- Files kept by the Bot API server are deleted after one day

</details>

<br>

---

## 🤖 Bot Commands

> **50+ commands** with short aliases for power users. All commands support inline keyboard navigation.

<details open>
<summary><b>📌 General Commands</b></summary>
<br>

| Command | Alias | Description |
|---------|:-----:|-------------|
| `/start` | — | Open the main bot dashboard with quick-access buttons |
| `/help` | — | Interactive help guide with categorized command list |
| `/settings` | — | Open bot settings menu (upload destination, preferences) |
| `/ping` | — | Check bot responsiveness and measure round-trip latency |
| `/speed` | — | Run a full network speed test (download + upload) |
| `/stats` | — | Open analytics dashboard with global, daily, and per-user stats |
| `/lang` | `/language` | Switch the bot's interface language |
| `/schedule <type> <HH:MM> <URL> [name]` | — | Run a task at the next `HH:MM` in the `TZ` time zone. Types: `mirror`, `zip`, `unzip`, `mp3`, `audio`, `video` |

</details>

<details open>
<summary><b>📥 Download Commands</b></summary>
<br>

| Command | Alias | Description |
|---------|:-----:|-------------|
| `/mirror <URL>` | `/m` | Download file from URL → upload to default cloud storage |
| `/leech <URL>` | `/l` | Download file from URL → send back to Telegram chat |
| `/viking <URL>` | `/v` | Download file from URL → upload to Viking File storage |
| `/ytdlp <URL>` | `/y`, `/yt` | Download video via yt-dlp → upload to cloud storage |
| `/ytdlpleech <URL>` | `/yl` | Download video via yt-dlp → send back to Telegram chat |
| `/torrent <magnet/file>` | `/t` | Download via magnet link or `.torrent` file with file selection UI |
| `/clone <URL>` | `/cl` | Server-side copy between cloud remotes (no local download) |
| `/batch <URLs>` | — | Queue multiple URLs for sequential download |
| `/search <keyword>` | — | Pick a source, then search torrents by keyword with paginated results |
| `/searchall <keyword>` | — | Search all torrent sources at once |

**Download Flags** — Append these to any download command:

| Flag | Example | Description |
|------|---------|-------------|
| `-z` | `/mirror URL -z` | Compress download to ZIP before uploading |
| `-uz` | `/mirror URL -uz` | Extract archive after download completes (not `.rar`) |
| `-p PASSWORD` | `/mirror URL -z -p secret` | Password for the new ZIP, or for the archive to extract |
| `-n NAME` | `/mirror -n "My File.zip" URL` | Rename the file |
| `-name NAME` | `/batch -name My Batch -z` | Name of the batch. Batch options go before the links |

**Telegram File Support:**
- Reply to any document, video, or audio message with `/mirror` or `/leech` (no URL needed)
- Reply to a `.torrent` file with `/torrent` to start downloading
- The userbot can forward files from private channels if configured

**Cookies Support (Gofile, YouTube, etc.):**
To download from sites that require login or are strictly rate-limited (like **Gofile** or age-restricted YouTube videos):
1. Extract your cookies from your browser using an extension like **Get cookies.txt LOCALLY**.
2. Save the file as `cookies.txt`.
3. Send `cookies.txt` to the bot from an admin account. Files from other users are ignored.
4. The bot checks the file, saves it as `config/cookies.txt`, and uses it for later downloads.

</details>

<details>
<summary><b>📋 Task Management</b></summary>
<br>

| Command | Alias | Description |
|---------|:-----:|-------------|
| `/status` | `/st` | List all active tasks with real-time progress bars, speed, and ETA |
| `/cancel <ID>` | `/c` | Cancel a specific task by its ID. Cleans up partial downloads |
| `/cancelall` | — | Cancel **all** running tasks at once (owner/admin only) |
| `/notify <webhook URL>` | — | Send a JSON POST to this URL when one of your tasks finishes or fails. `/notify off` removes it |

**Task Progress Display:**
- Progress bars update every few seconds
- In a private chat you see your own tasks, in a group the tasks of that group. Admins see all tasks
- Shows: file name, percentage, speed, downloaded/total size, ETA
- Inline buttons for cancel and refresh

</details>

<details>
<summary><b>🔄 Task Recovery</b></summary>
<br>

There is no command for this. When the bot starts, it puts every task that a restart or crash interrupted back into the queue. Downloads continue from the part that is already on disk where the source allows it.

</details>

<details>
<summary><b>📂 File Manager (Google Drive)</b></summary>
<br>

| Command | Alias | Description |
|---------|:-----:|-------------|
| `/ls [path]` | `/dir` | List files and folders in the current or specified Drive path |
| `/mkdir <name>` | — | Create a new folder in the current Drive path |
| `/rm <file>` | — | Delete a file or folder (with confirmation prompt) |
| `/mv <src> <dst>` | — | Move or rename a file/folder |
| `/share <file>` | — | Generate a public shareable link for a file |
| `/find <keyword>` | — | Search for files across your entire Drive by name |

**Navigation:**
- Inline keyboard buttons for browsing directories
- Pagination for large directory listings
- File size and modification date displayed

</details>

<details>
<summary><b>💾 Multi-Storage Management</b></summary>
<br>

| Command | Description |
|---------|-------------|
| `/storages` | List all configured rclone remotes with their types and paths |
| `/setstorage <remote:/path>` | Set the default upload destination for all subsequent tasks. Kept after a restart, in place of `RCLONE_DEST` |

**Supported Storage Providers** (via rclone):
Google Drive, OneDrive, Mega, Amazon S3, Dropbox, Box, Backblaze B2, Azure Blob, Google Cloud Storage, FTP/SFTP, and [40+ more](https://rclone.org/overview/).

</details>

<details>
<summary><b>🎵 Media Processing</b></summary>
<br>

All media commands use **ffmpeg** under the hood. Reply to a video/audio message to process it.

| Command | Description |
|---------|-------------|
| `/extractaudio` | Extract the audio track from a video file and send as MP3/AAC |
| `/compress [quality]` | Compress video with quality presets: `low`, `medium`, `high` |
| `/thumbnail [timestamp]` | Generate a single thumbnail image at the specified timestamp (e.g., `00:01:30`) |
| `/screenshots [count]` | Generate N evenly-spaced screenshots from a video |
| `/subtitle` | Embed a subtitle as a selectable track. Send the subtitle file as a reply to the video, with the command as its caption |
| `/hardsub` | Hardcode (burn-in) subtitles permanently into the video. Used like `/subtitle` |
| `/rescale` | Rescale video resolution (e.g., 1080p → 720p) |
| `/convert <format>` | Convert between media formats: `mp4`, `mkv`, `mp3`, `aac`, `flac`, `wav`, etc. |
| `/mediainfo` | Display detailed metadata: codec, resolution, bitrate, duration, streams |

</details>

<details>
<summary><b>🖥️ System & Monitoring</b></summary>
<br>

| Command | Description |
|---------|-------------|
| `/system` | Detailed system status: CPU usage, RAM (used/total), Disk (used/total), Uptime, OS info |
| `/health` | Health check across all components: bot, database, aria2, rclone, ffmpeg, disk space |
| `/logs [N]` | Show the last N lines of the log, 50 by default (admin only) |
| `/logs file` | Send the whole log file (admin only) |

**Monitoring Features:**
- Resource usage metrics are exported via **Prometheus** at `/metrics`
- Configure alert thresholds and get notified via Telegram channels
- Storage usage metrics updated every 5 minutes automatically

</details>

<details>
<summary><b>🔐 Admin & User Management</b></summary>
<br>

| Command | Description |
|---------|-------------|
| `/authorize <ID>` | Grant bot access to a user by their Telegram User ID |
| `/unauthorize <ID>` | Revoke a user's access (they can no longer use the bot) |
| `/removeuser <ID>` | Delete a user and the tasks they scheduled. Their task history stays |
| `/setrole <ID> <role>` | Set a user's role. Roles: `admin` (can manage users), `user` (standard access) |
| `/setlimit <ID> <tasks> <bandwidth>` | Set a user's daily limits, for example `/setlimit 123 10 20GB`. `-1` = unlimited |
| `/setexpire <ID> <days>` | End a user's access after this many days. `-1` = never |
| `/users` | List all registered users with their roles, limits, usage stats, and expiration dates |
| `/join <link>` | **(Userbot)** Join a private channel or group via invite link |
| `/setalertchannel [ID]` | Set a Telegram channel to receive system alerts (CPU/RAM/Disk warnings) |

**Access Control Flow:**
1. Unknown user sends a message → Bot shows "Access Denied" and logs the attempt
2. Owner runs `/authorize <ID>` → User is added to the database with default limits
3. User can now use the bot within their role and limit constraints
4. Owner can adjust limits, set expiration, or revoke access at any time

</details>

<br>

---

## 🌐 Web Dashboard

> A single static page (`web/index.html`, about 40 KB) served by the Go binary. No framework, no build step.

### Accessing the Dashboard

| | |
|---|---|
| **URL** | `http://localhost:DASHBOARD_PORT` on the server (default port `80`) |
| **Login** | Use the `WEB_DASHBOARD_TOKEN` value from your `.env` file |

The dashboard has no encryption of its own, so Docker only opens it to the server itself. From another computer you can use an SSH tunnel and open `http://localhost:8080`:

```bash
ssh -L 8080:127.0.0.1:80 user@your-server
```

To publish it, or to use webhook mode, put an HTTPS reverse proxy in front. With [Caddy](https://caddyserver.com) on the server:

```
your-domain.com {
    reverse_proxy 127.0.0.1:8080
}
```

```env
DASHBOARD_PORT=8080
TRUST_PROXY_HEADERS=true
```

### What it shows

- Active tasks with progress, speed, and a cancel button
- A form to start a mirror task from a URL or magnet link
- CPU, RAM, and disk usage
- Basic bot statistics

User management and statistics are done through the bot commands (see [Bot Commands](#-bot-commands)).

### Real-time updates

The page keeps a WebSocket connection to `/api/ws` and receives task and system updates once per second. If the connection drops, it reconnects with an increasing delay (up to 30 seconds). The token is kept in `sessionStorage`, so it is gone when the tab closes.

<br>

---

## 📡 REST API

The API listens on port `:8080` inside the container and only covers what the web page needs.

| Method | Endpoint | Description |
|:------:|----------|-------------|
| `POST` | `/api/login` | Exchange `WEB_DASHBOARD_TOKEN` (`X-API-Key`) for a JWT valid 8 hours |
| `GET` | `/api/tasks` | List active tasks |
| `POST` | `/api/tasks` | Start a mirror task from a URL (`{"url": "..."}`) |
| `DELETE` | `/api/tasks?id=` | Cancel a task |
| `GET` | `/api/stats` | Bot statistics |
| `GET` | `/api/ws` | WebSocket with live task and system updates. Send the token as the first message |
| `GET` | `/api/health` | Health check, no login |
| `GET` | `/metrics` | Prometheus metrics. Scrape with `authorization: { credentials: <WEB_DASHBOARD_TOKEN> }` (Bearer) |

Everything except login and health needs `WEB_DASHBOARD_TOKEN` (or the JWT from login).

Log in, then start a task:

```bash
curl -X POST -H "X-API-Key: $WEB_DASHBOARD_TOKEN" http://localhost/api/login
# {"expiresIn":28800,"token":"eyJ..."}

curl -X POST -H "Authorization: Bearer $TOKEN" http://localhost/api/tasks \
  -d '{"url": "https://example.com/file.zip", "fileName": "backup.zip", "unzip": true, "password": "secret"}'
# 201 {"id":"...","status":"queued","fileName":"backup.zip","type":"mirror","progress":0, ...}
```

| Field | Default | Description |
|-------|---------|-------------|
| `url` | (required) | `http`, `https`, `ftp` or `magnet` link |
| `type` | `mirror` | `mirror`, `ytdlp`, `torrent` or `viking` |
| `fileName` | from the link | Name of the result |
| `zip`, `unzip` | `false` | Pack or extract before the upload |
| `password` | — | Password for `zip` or `unzip` |
| `quality` | — | For `ytdlp`, for example `720p`, `best` or `audio` |

The other answers:

```bash
GET    /api/tasks        # 200 [{"id":"...","status":"downloading","downloadedSize":1048576,"totalSize":4194304,"speed":524288, ...}]
DELETE /api/tasks?id=... # 200 without a body
GET    /api/stats        # 200 {"total_tasks":12,"completed_tasks":10,"failed_tasks":2,"total_bandwidth":734003200,"users_count":3, ...}
GET    /api/health       # 200 {"aria2_version":"1.37.0","status":"ok"}, or 503 if the database or aria2 does not answer
```

An error has the form `{"error": "..."}` with one of these codes:

| Code | Meaning |
|:----:|---------|
| `400` | The request or the link is not valid |
| `401` | The token is missing, wrong or expired |
| `404` | No active task with this ID |
| `409` | The same link is already being processed (`STOP_DUPLICATE`) |
| `429` | More than 60 requests per minute, or a task limit is reached |
| `500` | The bot failed. See the log |

<br>

---

## 📁 Project Structure

<details open>
<summary><b>📂 Full Project Tree</b></summary>
<br>

```
Zee-Mirror/
│
├── cmd/                               # Application entry points
│   ├── zee-mirror/                    # Main bot binary
│   └── session-gen/                   # Interactive Telegram session string generator
│
├── handlers/                          # Telegram command handlers (per-domain subpackages)
│   ├── admin/                         # Auth, users, roles, limits, alerts
│   ├── basic/                         # /start, /help, /ping, /lang, settings UI
│   ├── download/                      # Mirror, leech, batch, ytdlp, torrent tasks
│   ├── file/                          # Drive manager, storage switching, archives
│   ├── media/                         # ffmpeg processing commands
│   ├── search/                        # Torrent search with pagination
│   └── storage/                       # Upload targets: rclone, Viking, clone
│
├── internal/                          # Internal packages (not importable externally)
│   ├── api/                           # REST API & WebSocket server for dashboard
│   ├── config/                        # Env loading, validation, encrypted values
│   ├── crypto/                        # AES encryption helpers (`enc:` prefix)
│   ├── database/                      # SQLite/Postgres connections & migrations
│   ├── domain/                        # Domain entities and business types
│   ├── downloader/                    # Engines: aria2c RPC, yt-dlp, MTProto
│   ├── metrics/                       # Prometheus counters/gauges/histograms
│   ├── organizer/                     # Smart auto-categorization of uploads
│   ├── parser/                        # Reads the output of yt-dlp
│   ├── queue/                         # Waiting tasks and rate limits
│   ├── recovery/                      # Saves download progress
│   ├── repository/                    # Data access layer (+ mocks for tests)
│   ├── router/                        # Command & callback dispatch
│   ├── service/                       # Core BotService: task lifecycle & workers
│   ├── uploader/                      # Upload pipeline (rclone / Telegram)
│   └── userbot/                       # gotd MTProto client singleton
│
├── pkg/                               # Reusable utility packages
│   ├── chart/                         # Chart image rendering for statistics
│   ├── i18n/                          # Translations & language detection
│   └── utils/                         # Formatting & helper functions
│
├── plugins/                           # Extensible plugin system
│   ├── registry/                      # Plugin registration & discovery
│   ├── torrent/                       # aria2 engine for links and torrents
│   ├── ytdlp/                         # Video extractor extensions
│   └── drive/ · mega/ · telegram/     # Provider-specific integrations
│
├── web/                               # Lightweight dashboard (static page and script)
│
├── migrations/                        # Versioned SQL migrations (auto-applied on startup)
│   ├── 00000N_*.up.sql                # Schema changes in order
│   └── postgres/                      # PostgreSQL variant migration set
│
├── .github/workflows/                 # CI pipelines: ci-cd.yml, docker-publish.yml,
│                                      # release.yml (+ Dependabot config)
│
├── config/                            # Runtime directory (mounted): rclone.conf, cookies.txt,
│                                      # zee-mirror.log, backups/
├── requirements.txt                   # Versions of yt-dlp and speedtest-cli
├── Dockerfile                         # Multi-stage build bundling aria2, yt-dlp, rclone, ffmpeg, 7zz
├── docker-compose.yml                 # telegram-bot-api + zee-mirror services
├── Taskfile.yml                       # Dev task runner (build/test/lint/security)
├── .golangci.yml                      # GolangCI-Lint configuration
└── go.mod                             # Go module definition (Go 1.26.12)
```

</details>

<br>

---

## 🗄️ Database Schema

The bot uses **SQLite** by default (`DB_DRIVER=sqlite`, pure-Go driver — no CGO). PostgreSQL is also supported (`DB_DRIVER=postgres` + `DATABASE_URL` via pgx), with a dedicated migration set under `migrations/postgres/`. Migrations run automatically on startup. Going back to an older version is done by restoring a backup, not by undoing migrations.

### Backup and restore

With SQLite, the bot writes one copy of the database per day to `config/backups/` and keeps the last 7. Copy that folder to another machine from time to time. With PostgreSQL, use `pg_dump`.

To restore a copy, replace the date with the one you want:

```bash
docker compose stop zee-mirror
docker compose run --rm --no-deps zee-mirror sh -c "rm -f /app/data/zee-mirror.db-wal /app/data/zee-mirror.db-shm && cp /app/config/backups/zee-mirror-20260101.db /app/data/zee-mirror.db"
docker compose up -d
```

<details>
<summary><b>View Database Tables</b></summary>
<br>

**`users` table** — Registered bot users

| Column | Type | Description |
|--------|------|-------------|
| `id` | `INTEGER` (PK) | Telegram User ID |
| `username` | `TEXT` | Telegram username |
| `role` | `TEXT` | `user` or `admin` (default: `user`) |
| `language` | `TEXT` | Preferred interface language |
| `created_at` | `DATETIME` | Registration timestamp |
| `max_daily_tasks` | `INTEGER` | Daily task limit (`-1` = unlimited) |
| `max_daily_bandwidth` | `INTEGER` | Daily bandwidth limit in bytes |
| `expires_at` | `DATETIME` | Access expiration date (NULL = never) |

**`tasks` table** — Download/upload task records

| Column | Type | Description |
|--------|------|-------------|
| `id` | `TEXT` (PK) | UUID task identifier |
| `gid` | `TEXT` | aria2 GID or external download ID |
| `type` | `TEXT` | Task type: `mirror`, `leech`, `torrent`, `ytdlp`, `clone`, `viking` |
| `status` | `TEXT` | Current status: `pending`, `downloading`, `uploading`, `completed`, `failed`, `cancelled` |
| `url` | `TEXT` | Source URL |
| `file_name` | `TEXT` | Downloaded file name |
| `local_path` | `TEXT` | Local file system path |
| `remote_path` | `TEXT` | Cloud storage destination path |
| `remote_url` | `TEXT` | Generated share/index URL |
| `total_size` | `INTEGER` | Total file size in bytes |
| `downloaded_size` | `INTEGER` | Downloaded bytes so far |
| `uploaded_size` | `INTEGER` | Uploaded bytes so far |
| `chat_id` | `INTEGER` | Telegram chat ID |
| `user_id` | `INTEGER` | Owner's Telegram User ID |
| `created_at` | `DATETIME` | Task creation timestamp |
| `completed_at` | `DATETIME` | Task completion timestamp |
| `zip` | `BOOLEAN` | Compress before upload |
| `unzip` | `BOOLEAN` | Extract after download |
| `password` | `TEXT` | Archive password |
| `error` | `TEXT` | Error message (if failed) |
| `retries` | `INTEGER` | Retry attempt counter |

**`settings` table** — Key-value bot settings

| Column | Type | Description |
|--------|------|-------------|
| `key` | `TEXT` (PK) | Setting name |
| `value` | `TEXT` | Setting value |
| `updated_at` | `DATETIME` | Last modification timestamp |

**`task_checkpoints` table** — Recovery checkpoints

| Column | Type | Description |
|--------|------|-------------|
| `task_id` | `TEXT` | Reference to task ID |
| `stage` | `TEXT` | Checkpoint stage name |
| `data` | `TEXT` | Serialized checkpoint data |
| `created_at` | `DATETIME` | Checkpoint timestamp |

**Indexes:**
- `idx_tasks_user_id` — for per-user task queries
- `idx_tasks_status` — for active task filtering

</details>

<br>

---

## 🔨 Development

<details>
<summary><b>🖥️ Local Development (Without Docker)</b></summary>
<br>

**System Requirements:**
- Go 1.26+
- [Task](https://taskfile.dev) (task runner)
- aria2c, yt-dlp, rclone, ffmpeg, 7zz installed locally

```bash
# ─── Backend ───────────────────────────────
go mod download           # Install Go dependencies
task run                  # Run with go run
task build                # Build binary → bin/zee-mirror
task test                 # Run all tests with verbose output
task lint                 # Run GolangCI-Lint
task check                # Run ALL quality checks (tidy → fmt → vet → security → lint → test)
task all                  # Quality checks + build

# ─── Dashboard ─────────────────────────────
# Edit web/index.html, then copy it to ./dist (the server serves ./dist)
mkdir -p dist && cp web/index.html dist/
```

</details>

<details>
<summary><b>🐳 Docker Commands</b></summary>
<br>

```bash
# Build & start all services
task up
# Or: docker compose up -d --build

# Stop all services
task down
# Or: docker compose down

# View live logs
task logs
# Or: docker compose logs -f --no-log-prefix zee-mirror

# Rebuild after code changes
docker compose up -d --build

# Enter container shell (for debugging)
docker exec -it zee-mirror-bot sh

# Check container status
docker ps
```

</details>

<details>
<summary><b>📋 Taskfile Commands Reference</b></summary>
<br>

| Command | Description |
|---------|-------------|
| `task build` | Compile Go binary to `bin/zee-mirror` |
| `task run` | Run application directly with `go run` |
| `task test` | Run all unit tests with verbose output |
| `task lint` | Run GolangCI-Lint (12 linters) |
| `task fmt` | Auto-format code with `gofmt` + `goimports` |
| `task vet` | Static analysis with `go vet` |
| `task security` | Vulnerability scan with `govulncheck` |
| `task tidy` | Clean up `go.mod` and `go.sum` |
| `task check` | Run **all** quality checks sequentially |
| `task all` | Quality checks + build |
| `task pre-push` | Same as `check` — run before pushing to remote |
| `task up` | Build & start Docker containers |
| `task down` | Stop Docker containers |
| `task logs` | Tail Docker logs (no prefix) |
| `task clean` | Remove build artifacts and binaries |

</details>

<details>
<summary><b>🔍 Code Quality Tools</b></summary>
<br>

The project uses **GolangCI-Lint** with 12 linters enabled:

| Linter | Purpose |
|--------|---------|
| `errcheck` | Detect unchecked errors |
| `gosimple` | Simplify code suggestions |
| `govet` | Report suspicious constructs |
| `staticcheck` | Advanced static analysis |
| `unused` | Find unused code |
| `revive` | Fast, configurable linter |
| `gosec` | Security-focused checks |
| `gocritic` | Opinionated style checks |
| `misspell` | Spelling corrections |
| `bodyclose` | Detect unclosed HTTP bodies |
| `gofmt` | Formatting enforcement |
| `goimports` | Import ordering |

Configuration: `.golangci.yml` with 5-minute timeout and custom exclusion rules.

</details>

<br>

---

## 🔄 CI/CD Pipeline

Three **GitHub Actions** workflows ensure code quality on every push and PR:

| Workflow | Trigger | What it does |
|----------|---------|-------------|
| **CI/CD** (`ci-cd.yml`) | PR to `main`, and before every publish and release | GolangCI-Lint → `govulncheck` security audit → Tests with `-race` + coverage summary |
| **Docker Publish** (`docker-publish.yml`) | Push & PR to `main`, version tags | Build the Docker image and list known vulnerabilities in it (Trivy). Outside PRs, publish it after the CI/CD checks pass |
| **Release** (`release.yml`) | Version tags | After the CI/CD checks pass, publish a Linux archive (binary, migrations, web page) with its checksum |

> 🤖 **Dependabot** is configured for update PRs of Go modules, GitHub Actions, the Docker base images, and yt-dlp. Merge the yt-dlp PRs soon: old versions stop working on some sites.

<br>

---

## 🐛 Troubleshooting

<details>
<summary><b>🔇 Bot not responding</b></summary>

1. Verify `BOT_TOKEN` is correct and matches your bot
2. Ensure the bot is started in Telegram (send `/start`)
3. Check container is running: `docker ps`
4. Check logs for errors: `docker compose logs zee-mirror`
5. Verify the `telegram-bot-api` container is also running
</details>

<details>
<summary><b>❌ Upload failing to cloud storage</b></summary>

1. Ensure `config/rclone.conf` exists and is properly configured
2. Test rclone connectivity: `docker exec zee-mirror-bot rclone lsd your_remote:`
3. Verify `RCLONE_DEST` format: `remote_name:/path`
4. Check disk space — downloads need temporary local storage
</details>

<details>
<summary><b>🐢 Slow download speeds</b></summary>

1. Increase `MAX_CONCURRENT_DOWNLOADS` in `.env`
2. Run `/speed` to check server bandwidth
3. Check disk I/O with `/system`
4. For torrents, ensure port forwarding is configured if behind NAT
</details>

<details>
<summary><b>📦 Files larger than 2GB not working</b></summary>

1. Verify `TELEGRAM_API_ID` and `TELEGRAM_API_HASH` are set in `.env`
2. Ensure the `telegram-bot-api` container is running: `docker ps | grep telegram-bot-api`
3. Check local bot API logs: `docker compose logs telegram-bot-api`
</details>

<details>
<summary><b>🤖 Userbot not connecting / private channel download fails</b></summary>

1. Regenerate session string: `go run cmd/session-gen/main.go`
2. Ensure **all three** variables are set: `APP_ID`, `APP_HASH`, `USER_SESSION_STRING`
3. Check if the session string is expired (re-run the generator)
4. Review logs: look for "Userbot failed to start" messages
</details>

<details>
<summary><b>🌐 Dashboard not loading</b></summary>

1. The dashboard only opens on the server itself. From another computer use an SSH tunnel or an HTTPS reverse proxy
2. Verify port mapping: `docker ps` should show `127.0.0.1:80->8080/tcp`
3. On the server, try: `curl http://localhost:DASHBOARD_PORT/api/health`
4. Check browser console for any CORS or auth errors
</details>

<details>
<summary><b>🗄️ Database errors on startup</b></summary>

1. SQLite auto-migrates on startup — check logs for migration errors
2. If the database is damaged, restore a copy as described in [Backup and restore](#backup-and-restore). Deleting it loses all users, limits, and history
</details>

<details>
<summary><b>🎬 Media processing errors (ffmpeg)</b></summary>

1. Verify ffmpeg is installed: `docker exec zee-mirror-bot ffmpeg -version`
2. Check available disk space for temporary processing files
3. Some media formats may not be supported — check ffmpeg codec list
4. Review logs for specific ffmpeg error messages
</details>

<details>
<summary><b>📋 How to view logs</b></summary>

```bash
# Docker container logs (live)
docker compose logs -f zee-mirror

# Application log file (inside container)
docker exec zee-mirror-bot cat /app/config/zee-mirror.log

# Via Telegram bot
/logs
```
</details>

<br>

---

## 🤝 Contributing

Contributions are welcome! Here's how to get started:

1. **Fork** the repository
2. **Create** your branch: `git checkout -b feature/amazing-feature`
3. **Commit** with [Conventional Commits](https://www.conventionalcommits.org): `git commit -m 'feat: add amazing feature'`
4. **Push** to your fork: `git push origin feature/amazing-feature`
5. **Open** a Pull Request

**Before pushing**, always run the full quality check:

```bash
task check
```

### Development Guidelines

- Follow Go conventions and idiomatic patterns
- Write tests for new features and bug fixes
- Use `slog` for all logging (structured, with key-value pairs)
- Keep handlers focused — one file per feature area
- Use the `internal/` package for code not intended for external import
- Use `pkg/` only for truly reusable utilities

<br>

---

## 📄 License

Distributed under the **MIT License**. See [`LICENSE`](LICENSE) for details.

<br>

---

<div align="center">

**Built with ❤️ by Zee**

⭐ **Star this repo if you find it useful!** ⭐

<br>

<sub>
<a href="#-zee-mirror">Back to Top ↑</a>
</sub>

</div>