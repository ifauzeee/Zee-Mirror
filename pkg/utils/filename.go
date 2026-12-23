package utils

import (
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
	"zee-mirror/pkg/netguard"
)

func SanitizeFileName(filename string) string {
	filename = unsafeFileCharRe.ReplaceAllString(filename, "_")

	if len(filename) > 200 {
		ext := filepath.Ext(filename)
		if len(ext) > 20 { // not a real extension
			ext = ""
		}
		name := strings.TrimSuffix(filename, ext)
		if len(name) > 200-len(ext) {
			name = strings.ToValidUTF8(name[:200-len(ext)], "") // the cut can hit the middle of a letter
		}
		filename = name + ext
	}

	return filename
}

// SafeFileName keeps an untrusted name inside its folder: separators become "_".
// It returns "" for names that mean a parent folder, also once the extension is
// cut off ("...zip"), because extraction uses the bare name as a folder.
func SafeFileName(name string) string {
	name = strings.NewReplacer("/", "_", "\\", "_", "\x00", "_").Replace(name)
	if name == "." || name == ".." || strings.TrimSuffix(name, filepath.Ext(name)) == ".." {
		return ""
	}
	return name
}

func isIgnoredFileName(name string) bool {
	lowerName := strings.ToLower(name)
	ignoredNames := map[string]bool{
		"playlist.m3u8": true,
		"index.m3u8":    true,
		"master.m3u8":   true,
		"index.html":    true,
		"manifest.mpd":  true,
		"playlist.mpd":  true,
		"video.mp4":     true,
		"stream.m3u8":   true,
		"watch":         true,
		"video":         true,
		"embed":         true,
		"play":          true,
	}
	return ignoredNames[lowerName]
}

func getFileNameFromQuery(u *url.URL) string {
	q := u.Query()

	if rcd := q.Get("response-content-disposition"); rcd != "" {
		if _, params, err := mime.ParseMediaType(rcd); err == nil {
			if filename, ok := params["filename"]; ok && filename != "" {
				return SanitizeFileName(filename)
			}
		}
	}

	keys := []string{"filename", "file_name", "dn", "file", "zipname"}
	for _, key := range keys {
		if val := q.Get(key); val != "" {
			return SanitizeFileName(val)
		}
	}

	return ""
}

func getFileNameFromPixelDrain(u *url.URL) string {
	if strings.Contains(u.Host, "pixeldrain.com") && strings.HasPrefix(u.Path, "/api/file/") {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 4 {
			return SanitizeFileName(parts[3])
		}
	}
	return ""
}

func GetFileNameFromURL(urlStr string) string {
	if strings.HasPrefix(urlStr, "magnet:?") {
		return getMagnetFileName(urlStr)
	}

	u, err := url.Parse(urlStr)
	if err == nil {
		if name := getFileNameFromQuery(u); name != "" {
			return name
		}

		if name := getFileNameFromPixelDrain(u); name != "" {
			return name
		}

		if name := getPathFileName(u.Path); name != "" {
			return name
		}
	}

	return getFallbackFileName(urlStr)
}

func getMagnetFileName(urlStr string) string {
	if u, err := url.Parse(strings.Replace(urlStr, "magnet:?", "http://localhost/?", 1)); err == nil {
		if name := getFileNameFromQuery(u); name != "" {
			return name
		}
	}
	if idx := strings.Index(urlStr, "dn="); idx != -1 {
		name := urlStr[idx+3:]
		if endIdx := strings.Index(name, "&"); endIdx != -1 {
			name = name[:endIdx]
		}
		if unescaped, err := url.QueryUnescape(name); err == nil {
			return SanitizeFileName(unescaped)
		}
	}
	return "unknown_magnet"
}

func getPathFileName(path string) string {
	if path == "" || path == "/" {
		return ""
	}
	parts := strings.Split(path, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if parts[i] != "" {
			name := parts[i]
			if i > 0 && isIgnoredFileName(name) {
				continue
			}
			return SanitizeFileName(name)
		}
	}
	return ""
}

func getFallbackFileName(urlStr string) string {
	if idx := strings.Index(urlStr, "?"); idx != -1 {
		urlStr = urlStr[:idx]
	}

	parts := strings.Split(urlStr, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if parts[i] != "" {
			name := parts[i]
			if !strings.Contains(name, ":") && !strings.Contains(name, "?") {
				return SanitizeFileName(name)
			}
		}
	}

	return "unknown_file"
}

func ResolveFileName(urlStr string) string {
	client := netguard.Client(10 * time.Second)

	req, err := http.NewRequest("HEAD", urlStr, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")

	resp, err := client.Do(req)
	if err != nil {
		req.Method = "GET"
		resp, err = client.Do(req)
		if err != nil {
			return ""
		}
	}
	defer func() { _ = resp.Body.Close() }()

	cd := resp.Header.Get("Content-Disposition")
	if cd != "" {
		if _, params, err := mime.ParseMediaType(cd); err == nil {
			if filename, ok := params["filename"]; ok && filename != "" {
				return SanitizeFileName(filename)
			}
		}
	}

	if resp.Request.URL.String() != urlStr {
		return GetFileNameFromURL(resp.Request.URL.String())
	}

	return ""
}

func IsGenericName(name string) bool {
	if uuidNameRe.MatchString(name) {
		return true
	}
	return hexNameRe.MatchString(name)
}
