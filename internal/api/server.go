package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"zee-mirror/internal/metrics"
	"zee-mirror/internal/router"
	"zee-mirror/internal/service"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Server struct {
	Service    *service.BotService
	Hub        *Hub
	Router     *router.Router
	httpServer *http.Server
	Port       int
}

func NewServer(service *service.BotService, port int) *Server {
	return &Server{
		Service: service,
		Port:    port,
		Hub:     NewHub(),
	}
}

func (s *Server) SetRouter(r *router.Router) {
	s.Router = r
}

func (s *Server) Start() {
	trustProxyHeaders = s.Service.Config.TrustProxyHeaders
	mux := http.NewServeMux()

	auth := s.requireAuth

	mux.HandleFunc("/api/stats", auth(s.handleStats))
	mux.HandleFunc("/api/login", s.handleLogin)
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/metrics", auth(promhttp.Handler().ServeHTTP))
	mux.HandleFunc("/api/tasks", auth(s.handleTasks))

	mux.HandleFunc("/api/ws", s.handleWebsocket)

	if s.Service.Config.UseWebhook {
		mux.HandleFunc("/api/telegram/webhook", s.handleWebhook)
		slog.Info("Webhook endpoint registered at /api/telegram/webhook")
	}

	fs := http.FileServer(http.Dir("./dist"))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api") {
			path := filepath.Join("./dist", filepath.Clean("/"+r.URL.Path))
			_, err := os.Stat(path)

			if os.IsNotExist(err) {
				http.ServeFile(w, r, "./dist/index.html")
				return
			}
		}
		fs.ServeHTTP(w, r)
	}))

	addr := fmt.Sprintf(":%d", s.Port)
	slog.Info("Web Dashboard API starting", "addr", addr)

	allowedOrigin := s.Service.Config.DashboardURL
	if allowedOrigin == "" || allowedOrigin == "127.0.0.1" {
		allowedOrigin = "*"
	}

	s.httpServer = &http.Server{
		Addr:              addr,
		Handler:           securityHeaders(globalMiddleware(mux, allowedOrigin, s.Service.DB)),
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go s.Hub.Run()
	go s.broadcastLoop()

	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			globalRateLimiter.Cleanup()
		}
	}()

	go func() {
		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("API Server failed", "error", err)
		}
	}()
}

func (s *Server) Stop(ctx context.Context) error {
	if s.httpServer != nil {
		slog.Info("Shutting down Web Dashboard API Server...")
		return s.httpServer.Shutdown(ctx)
	}
	return nil
}

func (s *Server) broadcastLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		tasks := s.Service.TaskManager.GetActiveTasks()
		metrics.ActiveTasks.Set(float64(len(tasks)))

		// Nobody is watching: skip the system reads and JSON work.
		if s.Hub.ClientCount() == 0 {
			continue
		}

		var taskSnapshots []interface{}
		for _, t := range tasks {
			taskSnapshots = append(taskSnapshots, t.GetSnapshot())
		}

		update := map[string]interface{}{
			"type": "update",
			"data": map[string]interface{}{
				"tasks":  taskSnapshots,
				"system": systemInfo(0),
			},
		}

		payload, err := json.Marshal(update)
		if err == nil {
			s.Hub.Broadcast(payload)
		}
	}
}
