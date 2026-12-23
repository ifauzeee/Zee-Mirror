package file

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os/exec"
	"path"
	"slices"
	"strings"
	"time"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

// hasParentRef reports whether a path could leave the bot's folder through "..".
func hasParentRef(p string) bool {
	return slices.Contains(strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }), "..")
}

func denyAccess(s *service.BotService, message *tgbotapi.Message) {
	lang := s.GetUserLanguage(message.From.ID)
	s.Reply(message, i18n.Pick(lang, "❌ *Akses Ditolak*", "❌ *Access Denied*"))
}

func HandleDriveMkdir(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAdmin(message.From.ID) || hasParentRef(args) {
		denyAccess(s, message)
		return
	}
	if args == "" {
		s.Reply(message, i18n.Pick(lang, "⚠️ *Format Salah*\n\nGunakan: `/mkdir nama_folder`", "⚠️ *Wrong Format*\n\nUsage: `/mkdir folder_name`"))
		return
	}

	folderPath := s.Config.Dest() + "/" + args

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	configPath := s.TaskManager.ConfigDir + "/rclone.conf"
	cmd := exec.CommandContext(ctx, "rclone", "mkdir", folderPath, "--config", configPath)

	if err := cmd.Run(); err != nil {
		s.Reply(message, fmt.Sprintf(i18n.Pick(lang, "❌ *Gagal membuat folder*\n\nError: %s", "❌ *Could not create the folder*\n\nError: %s"), utils.EscapeMarkdownV2(err.Error())))
		return
	}

	s.Reply(message, fmt.Sprintf(i18n.Pick(lang, "✅ *Folder Berhasil Dibuat*\n\n📁 `%s`", "✅ *Folder Created*\n\n📁 `%s`"), utils.EscapeMarkdownV2(args)))
}

func HandleDriveDelete(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAdmin(message.From.ID) {
		s.Reply(message, i18n.Pick(lang, "❌ *Akses Ditolak*\nHanya Admin yang bisa menghapus file\\.", "❌ *Access Denied*\nOnly an Admin can delete files\\."))
		return
	}

	if args == "" {
		s.Reply(message, i18n.Pick(lang, "⚠️ *Format Salah*\n\nGunakan: `/rm nama_file_atau_folder`", "⚠️ *Wrong Format*\n\nUsage: `/rm file_or_folder_name`"))
		return
	}

	targetPath, ok := deletePath(s, args)
	if !ok || hasParentRef(args) {
		denyAccess(s, message)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	file, err := statDrive(ctx, s, targetPath)
	if err != nil {
		s.Reply(message, fmt.Sprintf(i18n.Pick(lang, "❌ *File atau folder tidak ditemukan*\n\n`%s`", "❌ *File or folder not found*\n\n`%s`"), utils.EscapeMarkdownV2Code(targetPath)))
		return
	}

	kind := i18n.Pick(lang, "file ini", "this file")
	if file.IsDir {
		kind = i18n.Pick(lang, "folder ini beserta isinya", "this folder and everything in it")
	}
	msg := tgbotapi.NewMessage(message.Chat.ID, fmt.Sprintf(i18n.Pick(lang, "⚠️ *Konfirmasi Hapus*\n\nHapus %s?\n📁 `%s`", "⚠️ *Confirm Deletion*\n\nDelete %s?\n📁 `%s`"), kind, utils.EscapeMarkdownV2Code(targetPath)))
	msg.ParseMode = tgbotapi.ModeMarkdownV2
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Hapus", "Delete"), "dr:df:id:"+s.StorePath(args)),
		tgbotapi.NewInlineKeyboardButtonData(i18n.Pick(lang, "Batal", "Cancel"), "dr:xf")))
	_, _ = s.Send(msg)
}

// parseMoveArgs splits "a b", "a name | another name" and "\"a name\" \"another name\"".
func parseMoveArgs(args string) (src, dst string, ok bool) {
	args = strings.NewReplacer("“", `"`, "”", `"`).Replace(strings.TrimSpace(args)) // phones type curly quotes
	switch {
	case strings.Contains(args, "|"):
		src, dst, _ = strings.Cut(args, "|")
	case strings.HasPrefix(args, `"`):
		src, dst, _ = strings.Cut(args[1:], `"`)
	default:
		src, dst, _ = strings.Cut(args, " ")
	}
	src, dst = strings.Trim(src, ` "`), strings.Trim(dst, ` "`)
	if strings.HasSuffix(dst, "/") { // into a folder
		dst += path.Base(src)
	}
	return src, dst, strings.Trim(src, "/. ") != "" && dst != ""
}

func HandleDriveMove(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAdmin(message.From.ID) || hasParentRef(args) {
		denyAccess(s, message)
		return
	}

	src, dst, ok := parseMoveArgs(args)
	if !ok {
		s.Reply(message, i18n.Pick(lang, "⚠️ *Format Salah*\n\nGunakan: `/mv sumber tujuan`, atau `/mv nama sumber | nama tujuan` bila ada spasi", "⚠️ *Wrong Format*\n\nUsage: `/mv source destination`, or `/mv source name | destination name` if there are spaces"))
		return
	}

	source := s.Config.Dest() + "/" + src
	dest := s.Config.Dest() + "/" + dst

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	configPath := s.TaskManager.ConfigDir + "/rclone.conf"
	cmd := exec.CommandContext(ctx, "rclone", "moveto", source, dest, "--config", configPath)

	if err := cmd.Run(); err != nil {
		s.Reply(message, fmt.Sprintf(i18n.Pick(lang, "❌ *Gagal memindahkan file*\n\nError: %s", "❌ *Could not move the file*\n\nError: %s"), utils.EscapeMarkdownV2(err.Error())))
		return
	}

	s.Reply(message, fmt.Sprintf(i18n.Pick(lang, "✅ *File Berhasil Dipindahkan*\n\n📄 `%s`\n➡️ `%s`", "✅ *File Moved*\n\n📄 `%s`\n➡️ `%s`"),
		utils.EscapeMarkdownV2Code(src),
		utils.EscapeMarkdownV2Code(dst)))
}

func HandleDriveShare(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAuthorized(message.From.ID) {
		return
	}
	if hasParentRef(args) {
		denyAccess(s, message)
		return
	}

	if args == "" {
		s.Reply(message, i18n.Pick(lang, "⚠️ *Format Salah*\n\nGunakan: `/share nama_file`", "⚠️ *Wrong Format*\n\nUsage: `/share file_name`"))
		return
	}

	targetPath := s.Config.Dest() + "/" + args

	statusMsg := tgbotapi.NewMessage(message.Chat.ID, i18n.Pick(lang, "🔗 *Membuat link berbagi\\.\\.\\.*", "🔗 *Creating the share link\\.\\.\\.*"))
	statusMsg.ParseMode = tgbotapi.ModeMarkdownV2
	sent, _ := s.Send(statusMsg)

	var link string
	if s.Config.IndexURL != "" {
		link = utils.IndexLink(s.Config.IndexURL, s.Config.Dest(), targetPath)
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		configPath := s.TaskManager.ConfigDir + "/rclone.conf"
		cmd := exec.CommandContext(ctx, "rclone", "link", targetPath, "--config", configPath)
		output, err := cmd.Output()

		if err != nil {
			editMsg := tgbotapi.NewEditMessageText(message.Chat.ID, sent.MessageID,
				fmt.Sprintf(i18n.Pick(lang, "❌ *Gagal membuat link*\n\nError: %s", "❌ *Could not create the link*\n\nError: %s"), utils.EscapeMarkdownV2(err.Error())))
			editMsg.ParseMode = tgbotapi.ModeMarkdownV2
			_, _ = s.Send(editMsg)
			return
		}
		link = strings.TrimSpace(string(output))
	}

	text := fmt.Sprintf(i18n.Pick(lang, "✅ *Link Berbagi Dibuat*\n\n📄 File: `%s`\n🔗 Link: %s", "✅ *Share Link Created*\n\n📄 File: `%s`\n🔗 Link: %s"),
		utils.EscapeMarkdownV2(args),
		utils.EscapeMarkdownV2(link))

	editMsg := tgbotapi.NewEditMessageText(message.Chat.ID, sent.MessageID, text)
	editMsg.ParseMode = tgbotapi.ModeMarkdownV2
	_, _ = s.Send(editMsg)
}

func HandleDriveSearch(s *service.BotService, message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	if !s.IsAuthorized(message.From.ID) {
		return
	}
	if args == "" {
		s.Reply(message, i18n.Pick(lang, "⚠️ *Format Salah*\n\nGunakan: `/find kata_kunci`", "⚠️ *Wrong Format*\n\nUsage: `/find keyword`"))
		return
	}

	statusMsg := tgbotapi.NewMessage(message.Chat.ID, i18n.Pick(lang, "🔍 *Mencari file\\.\\.\\.*", "🔍 *Searching\\.\\.\\.*"))
	statusMsg.ParseMode = tgbotapi.ModeMarkdownV2
	sent, _ := s.Send(statusMsg)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	configPath := s.TaskManager.ConfigDir + "/rclone.conf"
	searchPath := s.Config.Dest()

	slog.Info("Searching drive", "query", args, "path", searchPath)

	cmd := exec.CommandContext(ctx, "rclone", "lsjson", searchPath, "--config", configPath,
		"--include", "*"+args+"*", "-R", "--max-depth", "5", "--ignore-case")
	output, err := cmd.Output()

	if err != nil {
		editMsg := tgbotapi.NewEditMessageText(message.Chat.ID, sent.MessageID,
			fmt.Sprintf(i18n.Pick(lang, "❌ *Gagal mencari file*\n\nError: %s", "❌ *Search failed*\n\nError: %s"), utils.EscapeMarkdownV2(err.Error())))
		editMsg.ParseMode = tgbotapi.ModeMarkdownV2
		_, _ = s.Send(editMsg)
		return
	}

	var rawFiles []service.DriveFile
	if err := json.Unmarshal(output, &rawFiles); err != nil {
		editMsg := tgbotapi.NewEditMessageText(message.Chat.ID, sent.MessageID,
			i18n.Pick(lang, "❌ *Hasil pencarian tidak bisa dibaca*", "❌ *Could not read the search results*"))
		editMsg.ParseMode = tgbotapi.ModeMarkdownV2
		_, _ = s.Send(editMsg)
		return
	}

	var files []service.DriveFile
	queryLower := strings.ToLower(args)
	for _, f := range rawFiles {
		if strings.Contains(strings.ToLower(f.Name), queryLower) {
			files = append(files, f)
		}
	}

	text := formatSearchResults(lang, args, files)
	keyboard := buildSearchNavigationKeyboard(s, lang, files)
	editMsg := tgbotapi.NewEditMessageText(message.Chat.ID, sent.MessageID, text)
	editMsg.ParseMode = tgbotapi.ModeMarkdownV2
	editMsg.ReplyMarkup = &keyboard
	_, _ = s.Send(editMsg)
}

func formatSearchResults(lang, query string, files []service.DriveFile) string {
	var text strings.Builder

	text.WriteString(i18n.Pick(lang, "🔍 *HASIL PENCARIAN*\n", "🔍 *SEARCH RESULTS*\n"))
	text.WriteString("━━━━━━━━━━━━━━━━━━━━━━\n\n")
	fmt.Fprintf(&text, i18n.Pick(lang, "🔎 Kata kunci: `%s`\n\n", "🔎 Keyword: `%s`\n\n"), utils.EscapeMarkdownV2(query))

	if len(files) == 0 {
		text.WriteString(i18n.Pick(lang, "📭 _Tidak ada file ditemukan_\n", "📭 _No files found_\n"))
	} else {
		maxShow := drivePageSize
		if len(files) > maxShow {
			fmt.Fprintf(&text, i18n.Pick(lang, "📊 Menampilkan %d dari %d hasil\n\n", "📊 Showing %d of %d results\n\n"), maxShow, len(files))
		}

		text.WriteString(i18n.Pick(lang, "📂 *FILE DITEMUKAN*\n", "📂 *FILES FOUND*\n"))

		for i, f := range files {
			if i >= maxShow {
				break
			}
			icon := IconFolder
			if !f.IsDir {
				icon = getFileIcon(f.Name)
			}
			size := ""
			if !f.IsDir {
				size = fmt.Sprintf(" \\(%s\\)", utils.EscapeMarkdownV2(utils.FormatBytes(f.Size)))
			}
			name := f.Path
			if name == "" {
				name = f.Name
			}
			fmt.Fprintf(&text, "%d\\. %s `%s`%s\n", i+1, icon, utils.EscapeMarkdownV2Code(utils.TruncateString(name, 45)), size)
		}
	}

	text.WriteString("\n━━━━━━━━━━━━━━━━━━━━━━")
	return text.String()
}
