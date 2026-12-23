package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if s.Service.SQLDB != nil {
		if err := s.Service.SQLDB.PingContext(ctx); err != nil {
			slog.Error("Health check failed", "component", "database", "error", err)
			writeError(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
	}

	version, err := s.Service.Aria2Version()
	if err != nil {
		slog.Error("Health check failed", "component", "aria2", "error", err)
		writeError(w, http.StatusServiceUnavailable, "aria2 unavailable")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "aria2_version": version})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	stats, err := s.Service.DB.GetBotStats(ctx)
	if err == nil {
		stats["users_count"], err = s.Service.DB.GetCount(ctx)
	}
	if err != nil {
		slog.Error("Failed to read stats", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to read stats")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(stats); err != nil {
		slog.Error("Failed to encode stats response", "error", err)
	}
}

// systemInfo reads CPU, RAM, disk and uptime. A failed reading stays 0 instead of
// crashing the process (gopsutil returns a nil pointer on error).
// cpuWait 0 returns the load since the previous call and does not block.
func systemInfo(cpuWait time.Duration) map[string]interface{} {
	info := map[string]interface{}{"cpu": 0.0, "ram": 0.0, "disk": 0.0, "uptime": uint64(0)}
	if c, err := cpu.Percent(cpuWait, false); err == nil && len(c) > 0 {
		info["cpu"] = c[0]
	}
	if v, err := mem.VirtualMemory(); err == nil && v != nil {
		info["ram"] = v.UsedPercent
	}
	if d, err := disk.Usage("/"); err == nil && d != nil {
		info["disk"] = d.UsedPercent
	}
	if h, err := host.Info(); err == nil && h != nil {
		info["uptime"] = h.Uptime
		info["os"] = h.OS
		info["arch"] = h.KernelArch
	}
	return info
}
