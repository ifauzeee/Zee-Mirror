package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"zee-mirror/internal/domain"

	"github.com/golang-jwt/jwt/v5"
)

const tokenLifetime = 8 * time.Hour

func jwtKey(secret string) []byte {
	h := sha256.Sum256([]byte(secret))
	return h[:]
}

// checkToken accepts the raw dashboard token or a JWT signed with it, so REST and websocket share one
// auth seam. The raw token never expires and returns a zero time.
func (s *Server) checkToken(tokenStr string) (expires time.Time, ok bool) {
	if tokenStr == "" || s.Service.Config.DashboardToken == "" {
		return time.Time{}, false
	}
	if subtle.ConstantTimeCompare([]byte(tokenStr), []byte(s.Service.Config.DashboardToken)) == 1 {
		return time.Time{}, true
	}
	token, err := jwt.Parse(tokenStr, func(_ *jwt.Token) (interface{}, error) {
		return jwtKey(s.Service.Config.DashboardToken), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil {
		return time.Time{}, false
	}
	exp, err := token.Claims.GetExpirationTime()
	if err != nil {
		return time.Time{}, false
	}
	return exp.Time, true
}

func (s *Server) validDashboardToken(tokenStr string) bool {
	_, ok := s.checkToken(tokenStr)
	return ok
}

// audit records requests that change something. Requests without a valid token only reach the log:
// they would let anybody fill the database.
func (s *Server) audit(r *http.Request, allowed bool) {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return
	}
	ip := getClientIP(r)
	if !allowed {
		slog.Warn("Rejected dashboard request", "method", r.Method, "path", r.URL.Path, "ip", ip)
		return
	}
	err := s.Service.DB.LogAudit(r.Context(), domain.AuditEntry{
		Action:    r.Method + " " + r.URL.Path,
		ActorName: "dashboard",
		Resource:  r.URL.Path,
		Details:   r.URL.RawQuery,
		IPAddress: ip,
	})
	if err != nil {
		slog.Warn("Failed to log audit entry", "error", err)
	}
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Bearer takes the JWT from /api/login or the raw token (what a Prometheus scraper can send).
		bearer, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		allowed := s.validDashboardToken(bearer) || s.validDashboardToken(r.Header.Get("X-API-Key"))
		s.audit(r, allowed)
		if !allowed {
			writeError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		next(w, r)
	}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	apiKey := r.Header.Get("X-API-Key")
	if s.Service.Config.DashboardToken == "" ||
		subtle.ConstantTimeCompare([]byte(apiKey), []byte(s.Service.Config.DashboardToken)) != 1 {
		slog.Warn("Dashboard login failed", "ip", getClientIP(r))
		writeError(w, http.StatusUnauthorized, "invalid api key")
		return
	}

	now := time.Now()
	claims := jwt.MapClaims{
		"sub": "dashboard",
		"iat": now.Unix(),
		"exp": now.Add(tokenLifetime).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(jwtKey(s.Service.Config.DashboardToken))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate token")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"token":     signed,
		"expiresIn": int(tokenLifetime.Seconds()),
	})
	slog.Info("Dashboard login", "ip", getClientIP(r))
}
