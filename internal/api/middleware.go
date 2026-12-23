package api

import (
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/getsentry/sentry-go"
)

type gzipResponseWriter struct {
	io.Writer
	http.ResponseWriter
}

func (w gzipResponseWriter) Write(b []byte) (int, error) {
	return w.Writer.Write(b)
}

type contextKey string

type apiRateLimiter struct {
	requests map[string]*rateEntry
	limit    int
	window   time.Duration
	mu       sync.Mutex
}

type rateEntry struct {
	resetAt time.Time
	count   int
}

func newAPIRateLimiter(limit int, window time.Duration) *apiRateLimiter {
	return &apiRateLimiter{
		requests: make(map[string]*rateEntry),
		limit:    limit,
		window:   window,
	}
}

func (rl *apiRateLimiter) Allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	entry, exists := rl.requests[key]
	if !exists || now.After(entry.resetAt) {
		rl.requests[key] = &rateEntry{count: 1, resetAt: now.Add(rl.window)}
		return true
	}

	if entry.count >= rl.limit {
		return false
	}

	entry.count++
	return true
}

func (rl *apiRateLimiter) count(key string) int {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	entry, exists := rl.requests[key]
	if !exists || time.Now().After(entry.resetAt) {
		return 0
	}
	return entry.count
}

func (rl *apiRateLimiter) Cleanup() {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	for k, v := range rl.requests {
		if now.After(v.resetAt) {
			delete(rl.requests, k)
		}
	}
}

var globalRateLimiter = newAPIRateLimiter(60, time.Minute)

// trustProxyHeaders is set once at startup from TRUST_PROXY_HEADERS. Off by default:
// when the server is reachable directly, X-Forwarded-For is attacker-controlled and
// would let anyone dodge the rate limit and forge the IP in the audit log.
var trustProxyHeaders bool

func getClientIP(r *http.Request) string {
	if trustProxyHeaders {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			// The proxy appends the address it saw; everything before it was sent by the client.
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
		if xri := r.Header.Get("X-Real-IP"); xri != "" {
			return xri
		}
	}
	// Strip the port: otherwise every new connection gets its own rate-limit bucket.
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func globalMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := r.Header.Get("X-Request-ID")
		if reqID == "" {
			reqID = fmt.Sprintf("req-%d", time.Now().UnixNano())
		}
		w.Header().Set("X-Request-ID", reqID)

		const requestIDKey contextKey = "RequestID"
		ctx := context.WithValue(r.Context(), requestIDKey, reqID)
		r = r.WithContext(ctx)

		// Telegram sends every update from a few IPs and would be throttled by the per-IP limit.
		if r.URL.Path == "/api/telegram/webhook" {
			next.ServeHTTP(w, r)
			return
		}

		clientIP := getClientIP(r)
		rlKey := clientIP
		currentCount := globalRateLimiter.count(rlKey)
		remaining := globalRateLimiter.limit - currentCount
		if remaining < 0 {
			remaining = 0
		}
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(globalRateLimiter.limit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(globalRateLimiter.window).Unix(), 10))

		if !globalRateLimiter.Allow(rlKey) {
			w.Header().Set("Retry-After", strconv.Itoa(int(globalRateLimiter.window.Seconds())))
			writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}

		defer func() {
			if panicked := recover(); panicked != nil {
				sentry.CurrentHub().Recover(panicked)
				sentry.Flush(2 * time.Second)
				slog.Error("API panic recovered", "path", r.URL.Path, "panic", panicked)
				writeError(w, http.StatusInternalServerError, "internal server error")
			}
		}()

		// A websocket takes over the connection, which the gzip writer does not support.
		if r.URL.Path != "/api/ws" && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			defer gz.Close()

			gzw := gzipResponseWriter{Writer: gz, ResponseWriter: w}
			next.ServeHTTP(gzw, r)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-XSS-Protection", "1; mode=block")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}
