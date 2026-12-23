package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/service"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"
)

// The types a user can start from the dashboard. Leech needs a Telegram chat, clone and playlist a command.
var dashboardTaskTypes = []domain.TaskType{domain.TypeMirror, domain.TypeYTDLP, domain.TypeTorrent, domain.TypeViking}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		s.listTasks(w)
	case http.MethodPost:
		s.createTask(w, r)
	case http.MethodDelete:
		taskID := r.URL.Query().Get("id")
		if taskID == "" {
			writeError(w, http.StatusBadRequest, "id is required")
			return
		}
		if !s.Service.TaskManager.CancelTask(taskID) {
			writeError(w, http.StatusNotFound, i18n.Error(language(r), "no active task with this id"))
			return
		}
		w.WriteHeader(http.StatusOK)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) listTasks(w http.ResponseWriter) {
	tasks := s.Service.TaskManager.GetActiveTasks()
	snapshots := make([]interface{}, 0, len(tasks))
	for _, t := range tasks {
		snapshots = append(snapshots, t.GetSnapshot())
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(snapshots); err != nil {
		slog.Error("Failed to encode tasks response", "error", err)
	}
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL      string `json:"url"`
		Type     string `json:"type"`
		FileName string `json:"fileName"`
		Password string `json:"password"`
		Quality  string `json:"quality"`
		Zip      bool   `json:"zip"`
		Unzip    bool   `json:"unzip"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.URL == "" {
		writeError(w, http.StatusBadRequest, "URL is required")
		return
	}
	if !utils.IsValidURL(req.URL) {
		writeError(w, http.StatusBadRequest, i18n.Error(language(r), "URL must be http, https, ftp or magnet"))
		return
	}
	if req.Type == "" {
		req.Type = string(domain.TypeMirror)
	}
	if !slices.Contains(dashboardTaskTypes, domain.TaskType(req.Type)) {
		writeError(w, http.StatusBadRequest, "Unknown task type")
		return
	}

	task, err := s.Service.TaskManager.CreateTask(service.NewTask{
		Type: domain.TaskType(req.Type), URL: req.URL, FileName: req.FileName,
		Zip: req.Zip, Unzip: req.Unzip, Password: req.Password, Quality: req.Quality,
	})
	if err != nil {
		writeError(w, createTaskStatus(err), i18n.Error(language(r), err.Error()))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(task.GetSnapshot()); err != nil {
		slog.Error("Failed to encode created task response", "error", err)
	}
}

// language is the one the dashboard asks for. Other clients get English.
func language(r *http.Request) string {
	if r.Header.Get("Accept-Language") == "id" {
		return "id"
	}
	return "en"
}

func createTaskStatus(err error) int {
	switch {
	case errors.Is(err, domain.ErrLimitExceeded), errors.Is(err, domain.ErrQuotaExceeded):
		return http.StatusTooManyRequests
	case errors.Is(err, domain.ErrDuplicateTask):
		return http.StatusConflict
	case errors.Is(err, domain.ErrInvalidInput):
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}
