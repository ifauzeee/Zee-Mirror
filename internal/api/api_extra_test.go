package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func TestShouldSkipFile(t *testing.T) {
	cases := []struct {
		path, name string
		want       bool
	}{
		{"", "video: part1.mkv", true},
		{"", strings.Repeat("x", 41), true},
		{"", "mysql-bin.binlog", true},
		{"", "tqueue", true},
		{"", "webhooks", true},
		{"", "webhooks_db", true},
		{"", "normal.zip", false},
		{"some/path", "weird:name.bin", false}, // checks only apply at root
	}
	for _, c := range cases {
		assert.Equal(t, c.want, (&Server{}).shouldSkipFile(c.path, c.name), "path=%q name=%q", c.path, c.name)
	}
}

func TestResolveFileStatus_BasicEntries(t *testing.T) {
	s := newTestServer(t, "secret123")
	tmp := t.TempDir()

	if err := os.MkdirAll(filepath.Join(tmp, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "a.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(tmp)
	if err != nil || len(entries) < 2 {
		t.Fatalf("read temp dir: %v", err)
	}

	var dirEntry, fileEntry os.DirEntry
	for _, e := range entries {
		if e.IsDir() {
			dirEntry = e
		} else {
			fileEntry = e
		}
	}
	if dirEntry == nil || fileEntry == nil {
		t.Fatal("expected one dir and one file in temp dir")
	}

	name, status := s.resolveFileStatus(dirEntry, "sub", tmp)
	assert.Equal(t, "sub", name)
	assert.Equal(t, "folder", status)

	name, status = s.resolveFileStatus(fileEntry, "a.txt", tmp)
	assert.Equal(t, "a.txt", name)
	assert.Equal(t, "file", status)
}

func TestResolveFileStatus_FinishedTask(t *testing.T) {
	s := newTestServer(t, "secret123")
	repo := s.Service.DB.(*mocks.MockRepository)
	repo.On("GetTaskByID", mock.Anything, "abcd1234-5e6").Return(&domain.TaskRecord{FileName: "done.zip"}, nil)

	tmp := t.TempDir()
	sub := filepath.Join(tmp, "abcd1234-5e6")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(tmp)
	if err != nil || len(entries) == 0 {
		t.Fatalf("read temp dir: %v", err)
	}

	name, status := s.resolveFileStatus(entries[0], "abcd1234-5e6", tmp)
	assert.Equal(t, "done.zip", name)
	assert.Equal(t, "finished", status)
}

func TestResolveFileStatus_OrphanDir(t *testing.T) {
	s := newTestServer(t, "secret123")
	repo := s.Service.DB.(*mocks.MockRepository)
	repo.On("GetTaskByID", mock.Anything, "batch_9").Return(nil, nil)

	tmp := t.TempDir()
	sub := filepath.Join(tmp, "batch_9")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "leftover.bin"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(tmp)
	if err != nil || len(entries) == 0 {
		t.Fatalf("read temp dir: %v", err)
	}

	name, status := s.resolveFileStatus(entries[0], "batch_9", tmp)
	assert.Equal(t, "leftover.bin", name)
	assert.Equal(t, "orphan", status)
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

func TestRequireAuth_PerUserAPIKey(t *testing.T) {
	s := newTestServer(t, "secret123")
	repo := s.Service.DB.(*mocks.MockRepository)
	repo.On("GetUserByAPIKey", mock.Anything, "userkey").Return(&domain.User{ID: 7, IsActive: true}, nil)
	repo.On("GetUserByAPIKey", mock.Anything, "bannedkey").Return(&domain.User{ID: 8, IsActive: false}, nil)
	repo.On("GetUserByAPIKey", mock.Anything, "unknownkey").Return((*domain.User)(nil), domain.ErrNotFound)

	handler := s.requireAuth(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	req := httptest.NewRequest("GET", "/api/stats", nil)
	req.Header.Set("X-API-Key", "userkey")
	rec := httptest.NewRecorder()
	handler(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	req = httptest.NewRequest("GET", "/api/stats", nil)
	req.Header.Set("X-API-Key", "bannedkey")
	rec = httptest.NewRecorder()
	handler(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	req = httptest.NewRequest("GET", "/api/stats", nil)
	req.Header.Set("X-API-Key", "unknownkey")
	rec = httptest.NewRecorder()
	handler(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestRequireAuth_UserKeyIsReadOnlyAndLimited(t *testing.T) {
	s := newTestServer(t, "secret123")
	repo := s.Service.DB.(*mocks.MockRepository)
	repo.On("GetUserByAPIKey", mock.Anything, "userkey").Return(&domain.User{ID: 7, IsActive: true}, nil).Maybe()
	handler := s.requireAuth(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/api/tasks", http.StatusOK},
		{"POST", "/api/tasks", http.StatusUnauthorized},
		{"DELETE", "/api/tasks", http.StatusUnauthorized},
		{"GET", "/api/config", http.StatusUnauthorized},
		{"POST", "/api/config", http.StatusUnauthorized},
		{"GET", "/api/users", http.StatusUnauthorized},
		{"DELETE", "/api/explorer", http.StatusUnauthorized},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("X-API-Key", "userkey")
		rec := httptest.NewRecorder()
		handler(rec, req)
		assert.Equal(t, tc.want, rec.Code, tc.method+" "+tc.path)
	}
}

func TestAuth_EmptyDashboardTokenNeverMatches(t *testing.T) {
	s := newTestServer(t, "")

	req := httptest.NewRequest("POST", "/api/login", nil)
	rec := httptest.NewRecorder()
	s.handleLogin(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	assert.False(t, s.validDashboardToken(""))
}

func TestExplorer_DeleteRootAndSiblingBlocked(t *testing.T) {
	s := newTestServer(t, "secret123")
	root := s.Service.Config.DownloadDir
	assert.NoError(t, os.WriteFile(filepath.Join(root, "keep.txt"), []byte("x"), 0600))
	sibling := root + "-evil"
	assert.NoError(t, os.MkdirAll(sibling, 0750))
	t.Cleanup(func() { _ = os.RemoveAll(sibling) })

	// "sub/.." cleans to the root: must not wipe it.
	req := httptest.NewRequest("DELETE", "/api/explorer?path=sub/..", nil)
	rec := httptest.NewRecorder()
	s.handleExplorer(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.FileExists(t, filepath.Join(root, "keep.txt"))

	// A folder that only shares the name prefix is outside the root.
	req = httptest.NewRequest("DELETE", "/api/explorer?path=../"+filepath.Base(sibling), nil)
	rec = httptest.NewRecorder()
	s.handleExplorer(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.DirExists(t, sibling)
}

func TestConfig_SaveKeepsRealSecrets(t *testing.T) {
	s := newTestServer(t, "secret123")
	dir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(dir, ".env"),
		[]byte("BOT_TOKEN=abc123\nDATABASE_URL=postgres://u:pw@h/db\nLOG_LEVEL=info\n"), 0600))
	orig, _ := os.Getwd()
	assert.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(orig) })

	rec := httptest.NewRecorder()
	s.handleConfig(rec, httptest.NewRequest("GET", "/api/config", nil))
	assert.NotContains(t, rec.Body.String(), "abc123")
	assert.NotContains(t, rec.Body.String(), "pw@h")

	var got struct{ Config string }
	assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	edited := strings.Replace(got.Config, "LOG_LEVEL=info", "LOG_LEVEL=debug", 1)
	body, _ := json.Marshal(map[string]string{"config": edited})

	rec = httptest.NewRecorder()
	s.handleConfig(rec, httptest.NewRequest("POST", "/api/config", strings.NewReader(string(body))))
	assert.Equal(t, http.StatusOK, rec.Code)

	saved, _ := os.ReadFile(".env")
	assert.Contains(t, string(saved), "BOT_TOKEN=abc123")
	assert.Contains(t, string(saved), "DATABASE_URL=postgres://u:pw@h/db")
	assert.Contains(t, string(saved), "LOG_LEVEL=debug")
	assert.NotContains(t, string(saved), "REDACTED")
}

func TestWipeOrphans_RemovesRealTaskDirsOnly(t *testing.T) {
	s := newTestServer(t, "secret123")
	root := s.Service.Config.DownloadDir
	orphan := filepath.Join(root, "1a2b3c4d-5e6")
	other := filepath.Join(root, "movies")
	assert.NoError(t, os.Mkdir(orphan, 0750))
	assert.NoError(t, os.Mkdir(other, 0750))

	rec := httptest.NewRecorder()
	s.handleWipeOrphans(rec, httptest.NewRequest("POST", "/api/explorer/wipe-orphans", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.NoDirExists(t, orphan)
	assert.DirExists(t, other)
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

func (f *fakeAudit) ListAuditLogs(context.Context, int, int) ([]domain.AuditEntry, error) {
	return nil, nil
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

func TestPreview_NotGzipped(t *testing.T) {
	s := newTestServer(t, "secret123")
	assert.NoError(t, os.WriteFile(filepath.Join(s.Service.Config.DownloadDir, "a.txt"), []byte("hello world"), 0600))
	h := globalMiddleware(http.HandlerFunc(s.handlePreview), "*", nil)

	req := httptest.NewRequest("GET", "/api/explorer/preview?path=a.txt", nil)
	req.RemoteAddr = "203.0.113.40:1"
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Header().Get("Content-Encoding"))
	assert.Equal(t, "hello world", rec.Body.String())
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
