package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"zee-mirror/internal/config"
	"zee-mirror/internal/domain"
	"zee-mirror/internal/repository/mocks"
	"zee-mirror/internal/service"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/mock"
)

func newTestServer(t *testing.T, token string) *Server {
	t.Helper()
	cfg := &config.Config{
		DashboardToken: token,
		DownloadDir:    t.TempDir(),
	}
	bot, _ := tgbotapi.NewBotAPI("fake:token")
	mockRepo := new(mocks.MockRepository)
	mockRepo.On("Get", mock.Anything, mock.Anything).Return("", nil).Maybe()
	mockRepo.On("GetByID", mock.Anything, mock.Anything).Return(nil, domain.ErrNotFound).Maybe()
	mockRepo.On("Upsert", mock.Anything, mock.AnythingOfType("domain.User")).Return(nil).Maybe()
	mockRepo.On("GetActive", mock.Anything).Return([]domain.TaskRecord{}, nil).Maybe()

	svc := service.NewBotService(bot, cfg, mockRepo, nil)
	return NewServer(svc, 0)
}

func TestAuth_APIKey(t *testing.T) {
	handler := newTestServer(t, "secret123").requireAuth(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	for key, want := range map[string]int{"": http.StatusUnauthorized, "wrongtoken": http.StatusUnauthorized, "secret123": http.StatusOK} {
		req := httptest.NewRequest("GET", "/api/stats", nil)
		if key != "" {
			req.Header.Set("X-API-Key", key)
		}
		rec := httptest.NewRecorder()
		handler(rec, req)
		if rec.Code != want {
			t.Errorf("key %q: expected %d, got %d", key, want, rec.Code)
		}
	}
}

func TestNoCORSHeaders(t *testing.T) {
	handler := globalMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest("GET", "/api/stats", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if origin := rec.Header().Get("Access-Control-Allow-Origin"); origin != "" {
		t.Errorf("other websites must not read the API, got %s", origin)
	}
}

func TestWebhook_SecretRequired(t *testing.T) {
	s := newTestServer(t, "secret123")
	s.Service.Config.WebhookSecret = "webhooksecret"

	req := httptest.NewRequest("POST", "/api/telegram/webhook", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	s.handleWebhook(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for missing webhook secret, got %d", rec.Code)
	}
}

func TestWebhook_WrongSecret(t *testing.T) {
	s := newTestServer(t, "secret123")
	s.Service.Config.WebhookSecret = "webhooksecret"

	req := httptest.NewRequest("POST", "/api/telegram/webhook", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "wrongsecret")
	rec := httptest.NewRecorder()

	s.handleWebhook(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for wrong webhook secret, got %d", rec.Code)
	}
}

func TestWebhook_CorrectSecret(t *testing.T) {
	s := newTestServer(t, "secret123")
	s.Service.Config.WebhookSecret = "webhooksecret"

	req := httptest.NewRequest("POST", "/api/telegram/webhook", strings.NewReader(`{"update_id":1}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "webhooksecret")
	rec := httptest.NewRecorder()

	s.handleWebhook(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for correct webhook secret, got %d", rec.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := securityHeaders(inner)

	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	expected := map[string]string{
		"X-Content-Type-Options":  "nosniff",
		"X-Frame-Options":         "DENY",
		"Content-Security-Policy": contentSecurityPolicy,
		"Referrer-Policy":         "strict-origin-when-cross-origin",
	}

	for header, value := range expected {
		if got := rec.Header().Get(header); got != value {
			t.Errorf("header %s: expected %q, got %q", header, value, got)
		}
	}
}

func TestHealthEndpoint_NoAuth(t *testing.T) {
	s := newTestServer(t, "secret123")
	rec := httptest.NewRecorder()
	s.handleHealth(rec, httptest.NewRequest("GET", "/api/health", nil))

	// aria2 does not run in tests, and the answer must say so instead of "ok".
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "aria2 unavailable") {
		t.Errorf("expected 503 for aria2 without asking for a token, got %d %s", rec.Code, rec.Body)
	}
}

func TestServer_Structure(t *testing.T) {
	s := newTestServer(t, "secret123")

	if s.Service == nil {
		t.Error("Service should not be nil")
	}
	if s.Hub == nil {
		t.Error("Hub should not be nil")
	}
	if s.Port != 0 {
		t.Errorf("Port should be 0, got %d", s.Port)
	}
}

func TestWebSocket_NeedsTokenAsFirstMessage(t *testing.T) {
	s := newTestServer(t, "secret123")
	go s.Hub.Run()
	srv := httptest.NewServer(http.HandlerFunc(s.handleWebsocket))
	defer srv.Close()

	dial := func(token string) *websocket.Conn {
		conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"?token=secret123", nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		t.Cleanup(func() { _ = conn.Close() })
		if err := conn.WriteMessage(websocket.TextMessage, []byte(token)); err != nil {
			t.Fatal(err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		return conn
	}

	for _, token := range []string{"", "wrong"} {
		if _, _, err := dial(token).ReadMessage(); !websocket.IsCloseError(err, websocket.ClosePolicyViolation) {
			t.Errorf("token %q: expected a policy violation, got %v", token, err)
		}
	}

	conn := dial("secret123")
	for deadline := time.Now().Add(5 * time.Second); s.Hub.ClientCount() == 0 && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	s.Hub.Broadcast([]byte("hello"))
	if _, msg, err := conn.ReadMessage(); err != nil || string(msg) != "hello" {
		t.Errorf("valid token should receive updates, got %q, %v", msg, err)
	}
}
