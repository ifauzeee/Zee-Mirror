package utils

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Compiled once: these run for every task, URL or batch line.
var (
	unsafeFileCharRe = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
	textURLRe        = regexp.MustCompile(`https?://[^\s<>'"{}|\\^` + "`" + `\[\]]+`)
	textMagnetRe     = regexp.MustCompile(`magnet:\?xt=urn:[^\s]+`)
	urlSchemeRe      = regexp.MustCompile(`^(https?|ftp|magnet):`)
	uuidNameRe       = regexp.MustCompile(`^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$`)
	hexNameRe        = regexp.MustCompile(`^[a-fA-F0-9]{16,}$`)
)

func ExtractURLFromText(text string) string {
	matches := textURLRe.FindStringSubmatch(text)
	if len(matches) > 0 {
		return matches[0]
	}
	return ""
}

func ExtractMagnetFromText(text string) string {
	matches := textMagnetRe.FindStringSubmatch(text)
	if len(matches) > 0 {
		return matches[0]
	}
	return ""
}

func ParseFlags(args string) (url string, zip bool, unzip bool, password string, quality string, name string, subs string, hardsub bool) {
	parts := strings.Fields(args)

	for i := 0; i < len(parts); i++ {
		part := parts[i]
		switch part {
		case "-z":
			zip = true
		case "-uz":
			unzip = true
		case "-p":
			if i+1 < len(parts) {
				password = parts[i+1]
				i++
			}
		case "-q":
			if i+1 < len(parts) {
				quality = parts[i+1]
				i++
			}
		case "-s", "-subs":
			if i+1 < len(parts) {
				subs = parts[i+1]
				i++
			}
		case "-hs", "-hardsub":
			hardsub = true
		case "-n", "-name":
			var extracted string
			extracted, i = parseNameArg(parts, i)
			if extracted != "" {
				name = extracted
			}
		default:
			if url == "" && (strings.HasPrefix(part, "http") || strings.HasPrefix(part, "magnet:")) {
				url = part
			}
		}
	}

	return
}

func ExtractDest(args string) string {
	parts := strings.Fields(args)
	for i := 0; i < len(parts); i++ {
		part := parts[i]
		switch part {
		case "-z", "-uz", "-hs", "-hardsub":
		case "-p", "-q", "-s", "-subs":
			i++
		case "-n", "-name":
			for i+1 < len(parts) && !strings.HasPrefix(parts[i+1], "-") && !strings.HasPrefix(parts[i+1], "http") && !strings.HasPrefix(parts[i+1], "magnet:") {
				i++
			}
		default:
			if strings.HasPrefix(part, "http") || strings.HasPrefix(part, "magnet:") {
				continue
			}
			return part
		}
	}
	return ""
}

func parseNameArg(parts []string, currentIndex int) (string, int) {
	var nameParts []string
	i := currentIndex
	for i+1 < len(parts) {
		nextPart := parts[i+1]
		if strings.HasPrefix(nextPart, "-") {
			break
		}
		if strings.HasPrefix(nextPart, "http") || strings.HasPrefix(nextPart, "magnet:") {
			break
		}

		nameParts = append(nameParts, nextPart)
		i++
	}
	return strings.Join(nameParts, " "), i
}

func IsValidURL(s string) bool {
	return urlSchemeRe.MatchString(s)
}

func IsMagnetLink(s string) bool {
	return strings.HasPrefix(s, "magnet:?")
}

func CalculateDirSize(path string) (int64, error) {
	var size int64
	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			size += info.Size()
		}
		return err
	})
	return size, err
}

// IndexFileLink is the index-site page of one file, addressed by Drive IDs:
// /id/folder/<parentID>/file/<fileID>/<slug>. The slug is the lowercased name.
func IndexFileLink(base, parentID, fileID, name string) string {
	return fmt.Sprintf("%s/id/folder/%s/file/%s/%s",
		strings.TrimRight(base, "/"), parentID, fileID,
		url.PathEscape(strings.ToLower(name)))
}

// IndexLink is the page of a remote path on the index site, which shows the folder dest as its root.
func IndexLink(base, dest, target string) string {
	target = strings.ReplaceAll(target, "\\", "/")
	dest = strings.TrimRight(strings.ReplaceAll(dest, "\\", "/"), "/")
	rel, ok := strings.CutPrefix(target+"/", dest+"/")
	if !ok {
		if _, after, found := strings.Cut(target, ":"); found {
			rel = after
		} else {
			rel = target
		}
	}
	parts := strings.Split(strings.Trim(rel, "/"), "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.TrimRight(base, "/") + "/" + strings.Join(parts, "/")
}

// RunPiped runs cmd and passes its output to the two readers. It returns after both have read
// everything; reading from cmd.StdoutPipe while waiting would lose the last lines.
func RunPiped(cmd *exec.Cmd, stdout, stderr func(io.Reader)) error {
	outR, outW := io.Pipe()
	errR, errW := io.Pipe()
	cmd.Stdout, cmd.Stderr = outW, errW
	// A child process can keep the output open after cmd itself was stopped.
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		return err
	}

	var wg sync.WaitGroup
	for r, read := range map[*io.PipeReader]func(io.Reader){outR: stdout, errR: stderr} {
		wg.Go(func() {
			read(r)
			_, _ = io.Copy(io.Discard, r)
		})
	}
	err := cmd.Wait()
	_ = outW.Close()
	_ = errW.Close()
	wg.Wait()
	return err
}

func ScanLinesWithCR(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	for i := 0; i < len(data); i++ {
		if data[i] == '\n' || data[i] == '\r' {
			return i + 1, data[0:i], nil
		}
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()

	_, err = io.Copy(out, in)
	return err
}

// tokenRe matches a bot token, which is part of Telegram's file links and of the local Bot API's folders.
var tokenRe = regexp.MustCompile(`\d{6,}(:|%3A)[\w-]{30,}`)

// RedactToken hides bot tokens in text that is logged, stored or shown.
func RedactToken(s string) string {
	return tokenRe.ReplaceAllString(s, "<token>")
}

func DownloadFile(ctx context.Context, url, dst string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bad status: %s", resp.Status)
	}

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()

	_, err = io.Copy(out, resp.Body)
	return err
}
