package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

type fakeHTTPLimiter struct {
	allowed bool
	retry   time.Duration
	err     error
	key     string
	calls   int
}

func (f *fakeHTTPLimiter) Permitir(_ context.Context, key string, _ int, _ time.Duration) (bool, time.Duration, error) {
	f.calls++
	f.key = key
	return f.allowed, f.retry, f.err
}

func TestLimitByIP_BlocksWith429(t *testing.T) {
	limiter := &fakeHTTPLimiter{allowed: false, retry: 5 * time.Second}
	api := &API{rateLimiter: limiter}
	h := api.limitByIP("login", 10, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.RemoteAddr = "203.0.113.9:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d want 429", rec.Code)
	}
	if got := rec.Header().Get("Retry-After"); got != "5" {
		t.Fatalf("Retry-After=%q want 5", got)
	}
	if !strings.Contains(limiter.key, "203.0.113.9") {
		t.Fatalf("key=%q should include client ip", limiter.key)
	}
}

func TestLimitByIP_Allows(t *testing.T) {
	limiter := &fakeHTTPLimiter{allowed: true}
	api := &API{rateLimiter: limiter}
	h := api.limitByIP("login", 10, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/login", nil))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d want 204", rec.Code)
	}
	if limiter.calls != 1 {
		t.Fatalf("calls=%d want 1", limiter.calls)
	}
}

func TestLimitByEmpresa_UsesEmpresaKey(t *testing.T) {
	limiter := &fakeHTTPLimiter{allowed: true}
	api := &API{rateLimiter: limiter}
	h := api.limitByEmpresa("api", 10, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/clientes", nil)
	req = req.WithContext(platformauth.WithUser(req.Context(), platformauth.User{
		ID: "u1", EmpresaID: "emp-42", Rol: "administrador",
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if !strings.Contains(limiter.key, "empresa:emp-42") {
		t.Fatalf("key=%q should include empresa", limiter.key)
	}
}

func TestLimitByUsuario_UsesUserKey(t *testing.T) {
	limiter := &fakeHTTPLimiter{allowed: true}
	api := &API{rateLimiter: limiter}
	h := api.limitByUsuario("api", 10, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req = req.WithContext(platformauth.WithUser(req.Context(), platformauth.User{
		ID: "u-7", EmpresaID: "emp-42", Rol: "administrador",
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if !strings.Contains(limiter.key, "usuario:u-7") {
		t.Fatalf("key=%q should include usuario", limiter.key)
	}
}

func TestSessionSinLimite_NoInvocaLimiter(t *testing.T) {
	limiter := &fakeHTTPLimiter{allowed: false}
	api := &API{rateLimiter: limiter}
	authOnly := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(platformauth.WithUser(r.Context(), platformauth.User{
				ID: "u1", EmpresaID: "emp-1", Rol: platformauth.RolAdministrador,
			})))
		})
	}
	llamado := false
	h := api.sessionSinLimite(authOnly, []string{platformauth.RolAdministrador},
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			llamado = true
			w.WriteHeader(http.StatusNoContent)
		}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))

	if !llamado || rec.Code != http.StatusNoContent {
		t.Fatalf("llamado=%v status=%d", llamado, rec.Code)
	}
	if limiter.calls != 0 {
		t.Fatalf("limiter.calls=%d want 0", limiter.calls)
	}
}

func TestLimit_NilLimiterPassesThrough(t *testing.T) {
	api := &API{}
	h := api.limitByIP("login", 10, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/login", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", rec.Code)
	}
}

func TestClientIP_PrefersForwardedFor(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.1:1111"
	req.Header.Set("X-Forwarded-For", "198.51.100.7, 10.0.0.1")
	if got := clientIP(req); got != "198.51.100.7" {
		t.Fatalf("clientIP=%q want 198.51.100.7", got)
	}
}

func TestClientIP_UsesFlyHeader(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.1:1111"
	req.Header.Set("Fly-Client-IP", "198.51.100.8")
	if got := clientIP(req); got != "198.51.100.8" {
		t.Fatalf("clientIP=%q want 198.51.100.8", got)
	}
}
