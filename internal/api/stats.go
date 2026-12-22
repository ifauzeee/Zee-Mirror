package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"zee-mirror/plugins/torrent"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
)

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	version := "unknown"
	var err error
	if engine, ok := s.Service.TaskManager.Aria2Engine.(*torrent.Aria2Engine); ok && engine.RPC != nil {
		version, err = engine.RPC.GetVersion()
	}

	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"status":"error","component":"aria2","error":"` + err.Error() + `"}`))
		return
	}

	response := fmt.Sprintf(`{"status":"ok","aria2_version":"%s"}`, version)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(response))
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	stats, _ := s.Service.DB.GetBotStats(ctx)
	usersCount, _ := s.Service.DB.GetCount(ctx)
	if stats == nil {
		stats = make(map[string]interface{})
	}
	stats["users_count"] = usersCount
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
