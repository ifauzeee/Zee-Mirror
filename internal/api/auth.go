package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func jwtKey(secret string) []byte {
	h := sha256.Sum256([]byte(secret))
	return h[:]
}

// validDashboardToken accepts the raw dashboard token or a JWT signed with it,
// so REST and websocket share one auth seam.
func (s *Server) validDashboardToken(tokenStr string) bool {
	if tokenStr == "" || s.Service.Config.DashboardToken == "" {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(tokenStr), []byte(s.Service.Config.DashboardToken)) == 1 {
		return true
	}
	token, err := jwt.Parse(tokenStr, func(_ *jwt.Token) (interface{}, error) {
		return jwtKey(s.Service.Config.DashboardToken), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	return err == nil && token.Valid
}

// userKeyRoutes are the only routes a per-user API key may call, read-only.
// Everything else (config, users, files, tools) needs the dashboard token.
var userKeyRoutes = map[string]bool{"/api/tasks": true, "/api/stats": true}

func (s *Server) validUserKey(r *http.Request, key string) bool {
	if key == "" || r.Method != http.MethodGet || !userKeyRoutes[r.URL.Path] {
		return false
	}
	u, err := s.Service.DB.GetUserByAPIKey(r.Context(), key)
	return err == nil && u != nil && u.IsActive
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Bearer takes the JWT from /api/login or the raw token (what a Prometheus scraper can send).
		if bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && s.validDashboardToken(bearer) {
			next(w, r)
			return
		}

		key := r.Header.Get("X-API-Key")
		if s.validDashboardToken(key) || s.validUserKey(r, key) {
			next(w, r)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"Unauthorized"}`))
	}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	apiKey := r.Header.Get("X-API-Key")
	if s.Service.Config.DashboardToken == "" ||
		subtle.ConstantTimeCompare([]byte(apiKey), []byte(s.Service.Config.DashboardToken)) != 1 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid api key"}`))
		return
	}

	now := time.Now()
	claims := jwt.MapClaims{
		"sub": "dashboard",
		"iat": now.Unix(),
		"exp": now.Add(24 * time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(jwtKey(s.Service.Config.DashboardToken))
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"failed to generate token"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"token":     signed,
		"expiresIn": 86400,
	})
	slog.Info("Dashboard login", "ip", getClientIP(r))
}
