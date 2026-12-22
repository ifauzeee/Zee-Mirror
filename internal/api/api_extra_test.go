package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"zee-mirror/internal/domain"
	"zee-mirror/internal/repository/mocks"
)

func TestJWTKey_Deterministic(t *testing.T) {
	assert.Equal(t, jwtKey("abc"), jwtKey("abc"))
	assert.NotEqual(t, jwtKey("abc"), jwtKey("xyz"))
	assert.Len(t, jwtKey("abc"), 32)
}

func TestHandleLogin_MethodNotAllowed(t *testing.T) {
	s := newTestServer(t, "secret123")

	req := httptest.NewRequest("GET", "/api/login", nil)
	rec := httptest.NewRecorder()

	s.handleLogin(rec, req)

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
}

func TestHandleLogin_WrongKey(t *testing.T) {
	s := newTestServer(t, "secret123")

	req := httptest.NewRequest("POST", "/api/login", nil)
	req.Header.Set("X-API-Key", "wrong")
	rec := httptest.NewRecorder()

	s.handleLogin(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Body.String(), "invalid api key")
}

func TestHandleLogin_Success(t *testing.T) {
	s := newTestServer(t, "secret123")

	req := httptest.NewRequest("POST", "/api/login", nil)
	req.Header.Set("X-API-Key", "secret123")
	rec := httptest.NewRecorder()

	s.handleLogin(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	signed, _ := resp["token"].(string)
	assert.NotEmpty(t, signed)
	assert.InDelta(t, float64(86400), resp["expiresIn"], 0.001)

	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(signed, claims, func(*jwt.Token) (interface{}, error) {
		return jwtKey("secret123"), nil
	})
	assert.NoError(t, err)
	assert.Equal(t, "dashboard", claims["sub"])
}

func TestGetClientIP(t *testing.T) {
	t.Cleanup(func() { trustProxyHeaders = false })

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.1:1234"
	req.Header.Set("X-Real-IP", "10.0.0.2")
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 5.6.7.8")

	// Default: forged headers are ignored and the port is stripped.
	trustProxyHeaders = false
	assert.Equal(t, "10.0.0.1", getClientIP(req))

	trustProxyHeaders = true
	assert.Equal(t, "1.2.3.4", getClientIP(req))
	req.Header.Del("X-Forwarded-For")
	assert.Equal(t, "10.0.0.2", getClientIP(req))
}

func TestRateLimiter_AllowCountCleanup(t *testing.T) {
	rl := newAPIRateLimiter(2, 50*time.Millisecond)

	assert.True(t, rl.Allow("ip1"))
	assert.True(t, rl.Allow("ip1"))
	assert.False(t, rl.Allow("ip1")) // limit reached
	assert.True(t, rl.Allow("ip2"))  // independent keys
	assert.Equal(t, 2, rl.count("ip1"))

	time.Sleep(60 * time.Millisecond)
	assert.Equal(t, 0, rl.count("ip1")) // window expired

	rl.Cleanup()
	rl.mu.Lock()
	assert.Empty(t, rl.requests)
	rl.mu.Unlock()
}

func TestHandleStats(t *testing.T) {
	s := newTestServer(t, "secret123")
	repo := s.Service.DB.(*mocks.MockRepository)
	repo.On("GetBotStats", mock.Anything).Return(map[string]interface{}{"total_tasks": 3}, nil)
	repo.On("GetCount", mock.Anything).Return(7, nil)

	req := httptest.NewRequest("GET", "/api/stats", nil)
	rec := httptest.NewRecorder()

	s.handleStats(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "total_tasks")
	assert.Contains(t, rec.Body.String(), `"users_count":7`)
}

func TestHandleTasks_BadRequests(t *testing.T) {
	s := newTestServer(t, "secret123")

	req := httptest.NewRequest("POST", "/api/tasks", strings.NewReader("{invalid"))
	rec := httptest.NewRecorder()
	s.handleTasks(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	req = httptest.NewRequest("POST", "/api/tasks", strings.NewReader(`{"url":""}`))
	rec = httptest.NewRecorder()
	s.handleTasks(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "URL is required")

	req = httptest.NewRequest("POST", "/api/tasks", strings.NewReader(`{"url":"file:///app/config/rclone.conf"}`))
	rec = httptest.NewRecorder()
	s.handleTasks(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestRequireAuth_RejectsUnexpectedAlg(t *testing.T) {
	s := newTestServer(t, "secret123")
	handler := s.requireAuth(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	tok := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.MapClaims{"sub": "dashboard"})
	signed, err := tok.SignedString(jwtKey("secret123"))
	assert.NoError(t, err)

	req := httptest.NewRequest("GET", "/api/stats", nil)
	req.Header.Set("Authorization", "Bearer "+signed)
	rec := httptest.NewRecorder()
	handler(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	req = httptest.NewRequest("GET", "/api/stats", nil)
	req.Header.Set("Authorization", "Bearer "+mustHS256(t, "secret123"))
	rec = httptest.NewRecorder()
	handler(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func mustHS256(t *testing.T, secret string) string {
	t.Helper()
	claims := jwt.MapClaims{"sub": "dashboard", "exp": time.Now().Add(time.Hour).Unix()}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(jwtKey(secret))
	assert.NoError(t, err)
	return signed
}

func TestAuth_EmptyDashboardTokenNeverMatches(t *testing.T) {
	s := newTestServer(t, "")

	req := httptest.NewRequest("POST", "/api/login", nil)
	rec := httptest.NewRecorder()
	s.handleLogin(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	assert.False(t, s.validDashboardToken(""))
}

type fakeAudit struct {
	mu sync.Mutex
	n  int
	ch chan struct{}
}

func (f *fakeAudit) LogAudit(context.Context, domain.AuditEntry) error {
	f.mu.Lock()
	f.n++
	f.mu.Unlock()
	f.ch <- struct{}{}
	return nil
}

func TestMiddleware_AuditsOnlyChanges(t *testing.T) {
	audit := &fakeAudit{ch: make(chan struct{}, 10)}
	h := globalMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), "*", audit)

	get := httptest.NewRequest("GET", "/assets/app.js", nil)
	get.RemoteAddr = "203.0.113.20:1"
	h.ServeHTTP(httptest.NewRecorder(), get)

	post := httptest.NewRequest("POST", "/api/tasks", nil)
	post.RemoteAddr = "203.0.113.20:1"
	h.ServeHTTP(httptest.NewRecorder(), post)

	select {
	case <-audit.ch:
	case <-time.After(2 * time.Second):
		t.Fatal("POST should be audited")
	}
	time.Sleep(50 * time.Millisecond)
	audit.mu.Lock()
	defer audit.mu.Unlock()
	assert.Equal(t, 1, audit.n, "GET must not be audited")
}

func TestMiddleware_WebhookNotRateLimited(t *testing.T) {
	h := globalMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), "*", nil)

	for i := 0; i < globalRateLimiter.limit+20; i++ {
		req := httptest.NewRequest("POST", "/api/telegram/webhook", nil)
		req.RemoteAddr = "203.0.113.30:1"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d got %d, webhook must not be rate limited", i, rec.Code)
		}
	}
}

func TestRequireAuth_BearerAcceptsRawTokenAndJWT(t *testing.T) {
	s := newTestServer(t, "secret123")
	handler := s.requireAuth(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	for token, want := range map[string]int{
		"secret123":               http.StatusOK, // Prometheus-style scraper
		mustHS256(t, "secret123"): http.StatusOK,
		"wrong":                   http.StatusUnauthorized,
		"":                        http.StatusUnauthorized,
	} {
		req := httptest.NewRequest("GET", "/metrics", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler(rec, req)
		assert.Equal(t, want, rec.Code, "token %q", token)
	}
}
