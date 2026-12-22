package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
	"zee-mirror/internal/config"
)

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method == http.MethodPost {
		var settingsUpdate struct {
			DefaultMode        string `json:"DefaultMode"`
			AutoDeleteMessages bool   `json:"AutoDeleteMessages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&settingsUpdate); err != nil {
			http.Error(w, "Invalid settings", http.StatusBadRequest)
			return
		}

		s.Service.Settings.Mu.Lock()
		s.Service.Settings.AutoDeleteMessages = settingsUpdate.AutoDeleteMessages
		s.Service.Settings.DefaultMode = settingsUpdate.DefaultMode
		s.Service.Settings.Mu.Unlock()

		_ = s.Service.SettingsRepo.Set(ctx, "auto_delete_messages", fmt.Sprintf("%v", settingsUpdate.AutoDeleteMessages))
		_ = s.Service.SettingsRepo.Set(ctx, "default_mode", settingsUpdate.DefaultMode)
		w.WriteHeader(http.StatusOK)
		return
	}

	s.Service.Settings.Mu.RLock()
	defer s.Service.Settings.Mu.RUnlock()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(s.Service.Settings); err != nil {
		slog.Error("Failed to encode settings response", "error", err)
	}
}

const redactedMark = "***REDACTED***"

// secretHints: any .env key containing one of these is hidden in the editor.
// Name-based on purpose, so a new secret such as FOO_SECRET is covered without a list edit.
var secretHints = []string{
	"TOKEN", "SECRET", "HASH", "KEY", "SESSION", "PASSWORD", "DSN",
	"DATABASE_URL", "REDIS_URL", "OWNER_ID", "APP_ID", "API_ID",
}

func isSecretKey(key string) bool {
	key = strings.ToUpper(key)
	for _, h := range secretHints {
		if strings.Contains(key, h) {
			return true
		}
	}
	return false
}

// envLine splits "KEY=value"; ok is false for blanks, comments and lines without "=".
func envLine(line string) (key, val string, ok bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", "", false
	}
	k, v, found := strings.Cut(trimmed, "=")
	if !found {
		return "", "", false
	}
	return strings.TrimSpace(k), strings.TrimSpace(v), true
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		data, readErr := os.ReadFile(".env")
		if readErr != nil && !os.IsNotExist(readErr) {
			http.Error(w, "Failed to read .env", http.StatusInternalServerError)
			return
		}

		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			if key, _, ok := envLine(line); ok && isSecretKey(key) {
				lines[i] = key + "=" + redactedMark
			}
		}

		w.Header().Set("Content-Type", "application/json")
		if encodeErr := json.NewEncoder(w).Encode(map[string]string{"config": strings.Join(lines, "\n")}); encodeErr != nil {
			slog.Error("Failed to encode config response", "error", encodeErr)
		}
	case http.MethodPost:
		var req struct {
			Config string `json:"config"`
		}
		if decodeErr := json.NewDecoder(r.Body).Decode(&req); decodeErr != nil {
			http.Error(w, "Invalid request", http.StatusBadRequest)
			return
		}

		// The editor only ever saw redacted values: put the real ones back,
		// otherwise saving would overwrite BOT_TOKEN with the marker text.
		oldLines := map[string]string{}
		if old, err := os.ReadFile(".env"); err == nil {
			for _, line := range strings.Split(string(old), "\n") {
				if key, _, ok := envLine(line); ok {
					oldLines[key] = strings.TrimSpace(line)
				}
			}
		}
		var out []string
		for _, line := range strings.Split(req.Config, "\n") {
			if key, val, ok := envLine(line); ok && val == redactedMark {
				prev, had := oldLines[key]
				if !had {
					continue // marker with no real value behind it: drop it
				}
				line = prev
			}
			out = append(out, line)
		}

		if writeErr := os.WriteFile(".env", []byte(strings.Join(out, "\n")), 0600); writeErr != nil {
			http.Error(w, "Failed to write .env", http.StatusInternalServerError)
			return
		}

		slog.Info("Configuration updated from dashboard", "by", getClientIP(r))
		w.WriteHeader(http.StatusOK)
		if encodeErr := json.NewEncoder(w).Encode(map[string]string{"status": "Configuration updated. Restart may be required for some changes."}); encodeErr != nil {
			slog.Error("Failed to encode config update response", "error", encodeErr)
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleConfigReload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	newCfg := config.Reload()
	s.Service.TaskManager.Mu.Lock()
	s.Service.TaskManager.Config = newCfg
	s.Service.TaskManager.MaxConcurrent = newCfg.MaxConcurrentDownloads
	s.Service.TaskManager.StopDuplicate = newCfg.StopDuplicate
	s.Service.TaskManager.Mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]interface{}{
		"status":                   "ok",
		"message":                  "Config reloaded successfully",
		"max_concurrent_downloads": newCfg.MaxConcurrentDownloads,
		"stop_duplicate":           newCfg.StopDuplicate,
		"log_level":                newCfg.LogLevel,
	}); err != nil {
		slog.Error("Failed to encode config reload response", "error", err)
	}
}

func (s *Server) handleUpdateTools(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	extendDeadline(w, 90*time.Second)
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	cmd := execCommand(ctx, "yt-dlp", "-U")
	output, err := cmd.CombinedOutput()

	result := map[string]interface{}{
		"success": err == nil,
		"output":  string(output),
	}
	if err != nil {
		result["error"] = err.Error()
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		slog.Error("Failed to encode git status response", "error", err)
	}
}
