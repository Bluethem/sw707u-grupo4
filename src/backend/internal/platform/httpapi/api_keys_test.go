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

type apiKeysStoreFake struct {
	info          *platformauth.APIKeyInfo
	lista         []platformauth.APIKeyInfo
	creado        *platformauth.APIKeyInfo
	hashCreado    string
	desactivadoID string
	usoID         string
}

func (f *apiKeysStoreFake) ObtenerPorHash(context.Context, string) (*platformauth.APIKeyInfo, error) {
	return f.info, nil
}

func (f *apiKeysStoreFake) MarcarUso(_ context.Context, id string) error {
	f.usoID = id
	return nil
}

func (f *apiKeysStoreFake) Crear(_ context.Context, info platformauth.APIKeyInfo, hash string) (platformauth.APIKeyInfo, error) {
	f.creado = &info
	f.hashCreado = hash
	info.CreadoEn = time.Unix(1000, 0)
	return info, nil
}

func (f *apiKeysStoreFake) Listar(context.Context, string) ([]platformauth.APIKeyInfo, error) {
	return f.lista, nil
}

func (f *apiKeysStoreFake) Desactivar(_ context.Context, _ string, id string) error {
	f.desactivadoID = id
	return nil
}

type fakeUsoStore struct {
	permitido bool
	retry     time.Duration
	err       error
	registros []int
	leido     platformauth.UsoDia
}

func (f *fakeUsoStore) TomarCuota(context.Context, string, int) (bool, time.Duration, error) {
	return f.permitido, f.retry, f.err
}

func (f *fakeUsoStore) Registrar(_ context.Context, _ string, status int) error {
	f.registros = append(f.registros, status)
	return nil
}

func (f *fakeUsoStore) Leer(context.Context, string, time.Time) (platformauth.UsoDia, error) {
	return f.leido, nil
}

type fakeMetrics struct {
	comprobantes int64
	envios       int64
}

func (f *fakeMetrics) ComprobantesDelDia(context.Context, string, time.Time, time.Time) (int64, error) {
	return f.comprobantes, nil
}

func (f *fakeMetrics) EnviosSunatDelDia(context.Context, string, time.Time, time.Time) (int64, error) {
	return f.envios, nil
}

func reqWithUser(r *http.Request, empresaID string) *http.Request {
	return reqWithRol(r, empresaID, platformauth.RolAdministrador)
}

func reqWithRol(r *http.Request, empresaID, rol string) *http.Request {
	return r.WithContext(platformauth.WithUser(r.Context(), platformauth.User{
		ID: "u1", EmpresaID: empresaID, Rol: rol,
	}))
}

func apiKeyInfo(activo bool, scopes ...string) *platformauth.APIKeyInfo {
	return &platformauth.APIKeyInfo{
		ID: "k1", EmpresaID: "emp-1", Activo: activo,
		Scopes: scopes, RateLimitPerMin: 60, DailyRequestLimit: 1000,
	}
}

func TestAuthz_APIKeyWithScope(t *testing.T) {
	store := &apiKeysStoreFake{info: apiKeyInfo(true, platformauth.ScopeComprobantesWrite)}
	api := &API{apiKeys: store}

	var got platformauth.User
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = platformauth.UserFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/comprobantes", nil)
	req.Header.Set("X-API-Key", "ff_clave_prueba")
	rec := httptest.NewRecorder()
	api.authz(platformauth.ScopeComprobantesWrite, []string{platformauth.RolAdministrador}, next).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d want 204", rec.Code)
	}
	if got.EmpresaID != "emp-1" || got.Rol != platformauth.RolIntegracion || got.APIKeyID != "k1" {
		t.Fatalf("user=%+v", got)
	}
	if !got.HasScope(platformauth.ScopeComprobantesWrite) {
		t.Fatalf("scopes=%v", got.Scopes)
	}
	if store.usoID != "k1" {
		t.Fatalf("MarcarUso id=%q want k1", store.usoID)
	}
}

func TestAuthz_APIKeyMissingScope(t *testing.T) {
	store := &apiKeysStoreFake{info: apiKeyInfo(true, platformauth.ScopeCatalogoRead)}
	api := &API{apiKeys: store}

	llamado := false
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { llamado = true })
	req := httptest.NewRequest(http.MethodPost, "/api/v1/comprobantes", nil)
	req.Header.Set("X-API-Key", "ff_clave_prueba")
	rec := httptest.NewRecorder()
	api.authz(platformauth.ScopeComprobantesWrite, []string{platformauth.RolAdministrador}, next).ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d want 403", rec.Code)
	}
	if llamado {
		t.Fatal("el handler no debe ejecutarse sin scope")
	}
}

func TestAuthz_InvalidAPIKey(t *testing.T) {
	api := &API{apiKeys: &apiKeysStoreFake{info: apiKeyInfo(false, platformauth.ScopeComprobantesWrite)}}
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/productos", nil)
	req.Header.Set("X-API-Key", "ff_mala")
	rec := httptest.NewRecorder()
	api.authz(platformauth.ScopeCatalogoRead, []string{platformauth.RolAdministrador}, next).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401", rec.Code)
	}
}

func TestAuthz_APIKeyCuotaExcedida(t *testing.T) {
	store := &apiKeysStoreFake{info: apiKeyInfo(true, platformauth.ScopeComprobantesWrite)}
	uso := &fakeUsoStore{permitido: false, retry: 90 * time.Second}
	api := &API{apiKeys: store, uso: uso}

	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("no debe ejecutarse con cuota excedida")
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/comprobantes", nil)
	req.Header.Set("X-API-Key", "ff_clave_prueba")
	rec := httptest.NewRecorder()
	api.authz(platformauth.ScopeComprobantesWrite, []string{platformauth.RolAdministrador}, next).ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d want 429", rec.Code)
	}
	if got := rec.Header().Get("Retry-After"); got != "90" {
		t.Fatalf("Retry-After=%q want 90", got)
	}
	if len(uso.registros) != 1 || uso.registros[0] != http.StatusTooManyRequests {
		t.Fatalf("registros=%v", uso.registros)
	}
}

func TestAuthz_APIKeyRateLimitPorMinuto(t *testing.T) {
	store := &apiKeysStoreFake{info: apiKeyInfo(true, platformauth.ScopeComprobantesWrite)}
	limiter := &fakeHTTPLimiter{allowed: false, retry: 7 * time.Second}
	api := &API{apiKeys: store, rateLimiter: limiter}

	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("no debe ejecutarse con rate limit excedido")
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/comprobantes", nil)
	req.Header.Set("X-API-Key", "ff_clave_prueba")
	rec := httptest.NewRecorder()
	api.authz(platformauth.ScopeComprobantesWrite, []string{platformauth.RolAdministrador}, next).ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d want 429", rec.Code)
	}
	if !strings.Contains(limiter.key, "key:k1") {
		t.Fatalf("limiter key=%q must be por key", limiter.key)
	}
}

func TestAuthz_RegistraConsumo(t *testing.T) {
	store := &apiKeysStoreFake{info: apiKeyInfo(true, platformauth.ScopeCatalogoRead)}
	uso := &fakeUsoStore{permitido: true}
	api := &API{apiKeys: store, uso: uso}

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/productos", nil)
	req.Header.Set("X-API-Key", "ff_clave_prueba")
	rec := httptest.NewRecorder()
	api.authz(platformauth.ScopeCatalogoRead, []string{platformauth.RolAdministrador}, next).ServeHTTP(rec, req)

	if len(uso.registros) != 1 || uso.registros[0] != http.StatusCreated {
		t.Fatalf("registros=%v", uso.registros)
	}
}

func TestAuthz_RegistraStatusImplicito200(t *testing.T) {
	store := &apiKeysStoreFake{info: apiKeyInfo(true, platformauth.ScopeCatalogoRead)}
	uso := &fakeUsoStore{permitido: true}
	api := &API{apiKeys: store, uso: uso}

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/productos", nil)
	req.Header.Set("X-API-Key", "ff_clave_prueba")
	rec := httptest.NewRecorder()
	api.authz(platformauth.ScopeCatalogoRead, []string{platformauth.RolAdministrador}, next).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", rec.Code)
	}
	if len(uso.registros) != 1 || uso.registros[0] != http.StatusOK {
		t.Fatalf("registros=%v", uso.registros)
	}
}

func TestAuthzKeyOnly_ExigeAPIKey(t *testing.T) {
	api := &API{apiKeys: &apiKeysStoreFake{info: apiKeyInfo(true, platformauth.ScopeComprobantesWrite)}}
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("no debe ejecutarse sin API key")
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/comprobantes/libre", nil)
	rec := httptest.NewRecorder()
	api.authzKeyOnly(platformauth.ScopeComprobantesWrite, next).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401", rec.Code)
	}
}

func TestAuthzKeyOnly_ConAPIKey(t *testing.T) {
	api := &API{apiKeys: &apiKeysStoreFake{info: apiKeyInfo(true, platformauth.ScopeComprobantesWrite)}}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/comprobantes/libre", nil)
	req.Header.Set("X-API-Key", "ff_clave_prueba")
	rec := httptest.NewRecorder()
	api.authzKeyOnly(platformauth.ScopeComprobantesWrite, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d want 201", rec.Code)
	}
}

func TestAPIKey_NoPuedeEntrarARutasDeSesion(t *testing.T) {
	store := &apiKeysStoreFake{info: apiKeyInfo(true, platformauth.ScopeComprobantesWrite)}
	handler := NewAPIHandler(Dependencies{APIKeys: store})

	for _, ruta := range []string{"/api/v1/usuarios", "/api/v1/api-keys"} {
		req := httptest.NewRequest(http.MethodGet, ruta, nil)
		req.Header.Set("X-API-Key", "ff_clave_prueba")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s status=%d want 401", ruta, rec.Code)
		}
	}
}

func TestListarAPIKeys(t *testing.T) {
	store := &apiKeysStoreFake{lista: []platformauth.APIKeyInfo{{
		ID: "k1", EmpresaID: "emp-1", Nombre: "demo", KeyPrefix: "ff_1", Activo: true,
		Scopes: []string{platformauth.ScopeCatalogoRead}, DailyRequestLimit: 1000,
	}}}
	api := &API{apiKeys: store}
	req := reqWithRol(httptest.NewRequest(http.MethodGet, "/api/v1/api-keys", nil),
		"emp-1", platformauth.RolDesarrollador)
	rec := httptest.NewRecorder()
	api.listarAPIKeys(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"k1"`) {
		t.Fatalf("body=%s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"catalogo:read"`) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestCrearAPIKey(t *testing.T) {
	store := &apiKeysStoreFake{}
	api := &API{apiKeys: store}
	req := reqWithUser(httptest.NewRequest(http.MethodPost, "/api/v1/api-keys",
		strings.NewReader(`{"nombre":"tercero","scopes":["comprobantes:write","catalogo:read"],"rate_limit_per_min":30,"daily_request_limit":500}`)), "emp-1")
	rec := httptest.NewRecorder()
	api.crearAPIKey(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s want 201", rec.Code, rec.Body.String())
	}
	if store.creado == nil || store.creado.EmpresaID != "emp-1" || store.creado.RateLimitPerMin != 30 {
		t.Fatalf("creado=%+v", store.creado)
	}
	if store.creado.DailyRequestLimit != 500 || len(store.creado.Scopes) != 2 {
		t.Fatalf("creado=%+v", store.creado)
	}
	if store.creado.CreadoPor == nil || *store.creado.CreadoPor != "u1" {
		t.Fatalf("creado_por=%v want u1", store.creado.CreadoPor)
	}
	if !strings.HasPrefix(store.creado.KeyPrefix, "ff_") {
		t.Fatalf("prefix=%q", store.creado.KeyPrefix)
	}
	if !strings.Contains(rec.Body.String(), `"key":"ff_`) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestCrearAPIKey_RechazaScopeInvalido(t *testing.T) {
	api := &API{apiKeys: &apiKeysStoreFake{}}
	req := reqWithUser(httptest.NewRequest(http.MethodPost, "/api/v1/api-keys",
		strings.NewReader(`{"nombre":"x","scopes":["usuarios:write"]}`)), "emp-1")
	rec := httptest.NewRecorder()
	api.crearAPIKey(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want 400", rec.Code)
	}
}

func TestCrearAPIKey_ExigeScopes(t *testing.T) {
	api := &API{apiKeys: &apiKeysStoreFake{}}
	req := reqWithUser(httptest.NewRequest(http.MethodPost, "/api/v1/api-keys",
		strings.NewReader(`{"nombre":"x","scopes":[]}`)), "emp-1")
	rec := httptest.NewRecorder()
	api.crearAPIKey(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want 400", rec.Code)
	}
}

func TestCrearAPIKey_Defaults(t *testing.T) {
	store := &apiKeysStoreFake{}
	api := &API{apiKeys: store}
	req := reqWithUser(httptest.NewRequest(http.MethodPost, "/api/v1/api-keys",
		strings.NewReader(`{"nombre":"x","scopes":["comprobantes:read"]}`)), "emp-1")
	rec := httptest.NewRecorder()
	api.crearAPIKey(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d want 201", rec.Code)
	}
	if store.creado == nil || store.creado.RateLimitPerMin != 60 || store.creado.DailyRequestLimit != 1000 {
		t.Fatalf("creado=%+v", store.creado)
	}
}

func TestObtenerConsumo(t *testing.T) {
	store := &apiKeysStoreFake{lista: []platformauth.APIKeyInfo{{
		ID: "k1", EmpresaID: "emp-1", Nombre: "tienda", KeyPrefix: "ff_1",
		Scopes: []string{platformauth.ScopeComprobantesWrite}, DailyRequestLimit: 1000,
	}}}
	uso := &fakeUsoStore{permitido: true, leido: platformauth.UsoDia{Requests: 12, S2xx: 9, S4xx: 2, S429: 1}}
	api := &API{apiKeys: store, uso: uso, metrics: &fakeMetrics{comprobantes: 4, envios: 3}}
	req := reqWithRol(httptest.NewRequest(http.MethodGet, "/api/v1/developers/usage", nil),
		"emp-1", platformauth.RolDesarrollador)
	rec := httptest.NewRecorder()
	api.obtenerConsumo(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s want 200", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, fragmento := range []string{`"requests":12`, `"2xx":9`, `"429":1`, `"comprobantes_emitidos":4`, `"envios_sunat":3`} {
		if !strings.Contains(body, fragmento) {
			t.Fatalf("body=%s missing %s", body, fragmento)
		}
	}
}

func TestDesactivarAPIKey(t *testing.T) {
	store := &apiKeysStoreFake{}
	api := &API{apiKeys: store}
	req := reqWithUser(httptest.NewRequest(http.MethodDelete, "/api/v1/api-keys/k1", nil), "emp-1")
	req.SetPathValue("id", "k1")
	rec := httptest.NewRecorder()
	api.desactivarAPIKey(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d want 204", rec.Code)
	}
	if store.desactivadoID != "k1" {
		t.Fatalf("desactivadoID=%q", store.desactivadoID)
	}
}

func TestListarAPIKeys_NilStore(t *testing.T) {
	api := &API{}
	req := reqWithUser(httptest.NewRequest(http.MethodGet, "/api/v1/api-keys", nil), "emp-1")
	rec := httptest.NewRecorder()
	api.listarAPIKeys(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d want 500", rec.Code)
	}
}

func TestCrearAPIKey_NilStore(t *testing.T) {
	api := &API{}
	req := reqWithUser(httptest.NewRequest(http.MethodPost, "/api/v1/api-keys", strings.NewReader(`{"nombre":"x"}`)), "emp-1")
	rec := httptest.NewRecorder()
	api.crearAPIKey(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d want 500", rec.Code)
	}
}

func TestDesactivarAPIKey_NilStore(t *testing.T) {
	api := &API{}
	req := reqWithUser(httptest.NewRequest(http.MethodDelete, "/api/v1/api-keys/k1", nil), "emp-1")
	req.SetPathValue("id", "k1")
	rec := httptest.NewRecorder()
	api.desactivarAPIKey(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d want 500", rec.Code)
	}
}
