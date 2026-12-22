package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"zee-mirror/internal/domain"
	"zee-mirror/pkg/utils"
)

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req struct {
			URL      string `json:"url"`
			Type     string `json:"type"`
			FileName string `json:"fileName"`
			Password string `json:"password"`
			Quality  string `json:"quality"`
			Zip      bool   `json:"zip"`
			Unzip    bool   `json:"unzip"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}
		if req.URL == "" {
			http.Error(w, "URL is required", http.StatusBadRequest)
			return
		}
		if !utils.IsValidURL(req.URL) {
			http.Error(w, "URL must be http, https, ftp or magnet", http.StatusBadRequest)
			return
		}
		if req.Type == "" {
			req.Type = "mirror"
		}

		task, err := s.Service.TaskManager.CreateTask(domain.TaskType(req.Type), req.URL, req.FileName, 0, 0, 0, 0, req.Zip, req.Unzip, req.Password, req.Quality, 0, "", false)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		if err := json.NewEncoder(w).Encode(task.GetSnapshot()); err != nil {
			slog.Error("Failed to encode created task response", "error", err)
		}
		return
	}

	if r.Method == http.MethodDelete {
		taskID := r.URL.Query().Get("id")
		if taskID != "" {
			s.Service.TaskManager.CancelTask(taskID)
			w.WriteHeader(http.StatusOK)
			return
		}
	}

	tasks := s.Service.TaskManager.GetActiveTasks()
	var snapshots []interface{}
	for _, t := range tasks {
		snapshots = append(snapshots, t.GetSnapshot())
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(snapshots); err != nil {
		slog.Error("Failed to encode tasks response", "error", err)
	}
}
