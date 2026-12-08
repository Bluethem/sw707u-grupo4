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

func reqWithUser(r *http.Request, empresaID string) *http.Request {
	return r.WithContext(platformauth.WithUser(r.Context(), platformauth.User{
		ID: "u1", EmpresaID: empresaID, Rol: platformauth.RolAdministrador,
	}))
}

func TestAuthenticate_APIKey(t *testing.T) {
	key := "ff_clave_prueba"
	store := &apiKeysStoreFake{info: &platformauth.APIKeyInfo{
		ID: "k1", EmpresaID: "emp-1", Activo: true,
	}}
	api := &API{apiKeys: store}

	var gotEmpresa string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _ := platformauth.UserFromContext(r.Context())
		gotEmpresa = user.EmpresaID
		w.WriteHeader(http.StatusNoContent)
	})
	identity := func(h http.Handler) http.Handler { return h }

	req := httptest.NewRequest(http.MethodGet, "/api/v1/productos", nil)
	req.Header.Set("X-API-Key", key)
	rec := httptest.NewRecorder()
	api.authenticate(identity, next).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d want 204", rec.Code)
	}
	if gotEmpresa != "emp-1" {
		t.Fatalf("empresa=%q want emp-1", gotEmpresa)
	}
	if store.usoID != "k1" {
		t.Fatalf("MarcarUso id=%q want k1", store.usoID)
	}
}

func TestAuthenticate_InvalidAPIKey(t *testing.T) {
	api := &API{apiKeys: &apiKeysStoreFake{info: &platformauth.APIKeyInfo{ID: "k1", Activo: false}}}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	identity := func(h http.Handler) http.Handler { return h }

	req := httptest.NewRequest(http.MethodGet, "/api/v1/productos", nil)
	req.Header.Set("X-API-Key", "ff_mala")
	rec := httptest.NewRecorder()
	api.authenticate(identity, next).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401", rec.Code)
	}
}

func TestListarAPIKeys(t *testing.T) {
	store := &apiKeysStoreFake{lista: []platformauth.APIKeyInfo{{
		ID: "k1", EmpresaID: "emp-1", Nombre: "demo", KeyPrefix: "ff_1", Activo: true,
	}}}
	api := &API{apiKeys: store}
	req := reqWithUser(httptest.NewRequest(http.MethodGet, "/api/v1/api-keys", nil), "emp-1")
	rec := httptest.NewRecorder()
	api.listarAPIKeys(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"k1"`) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestCrearAPIKey(t *testing.T) {
	store := &apiKeysStoreFake{}
	api := &API{apiKeys: store}
	req := reqWithUser(httptest.NewRequest(http.MethodPost, "/api/v1/api-keys",
		strings.NewReader(`{"nombre":"tercero","rate_limit_per_min":30}`)), "emp-1")
	rec := httptest.NewRecorder()
	api.crearAPIKey(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s want 201", rec.Code, rec.Body.String())
	}
	if store.creado == nil || store.creado.EmpresaID != "emp-1" || store.creado.RateLimitPerMin != 30 {
		t.Fatalf("creado=%+v", store.creado)
	}
	if !strings.HasPrefix(store.creado.KeyPrefix, "ff_") {
		t.Fatalf("prefix=%q", store.creado.KeyPrefix)
	}
	if !strings.Contains(rec.Body.String(), `"key":"ff_`) {
		t.Fatalf("body=%s", rec.Body.String())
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

func TestCrearAPIKey_DefaultRateLimit(t *testing.T) {
	store := &apiKeysStoreFake{}
	api := &API{apiKeys: store}
	req := reqWithUser(httptest.NewRequest(http.MethodPost, "/api/v1/api-keys", strings.NewReader(`{"nombre":"x"}`)), "emp-1")
	rec := httptest.NewRecorder()
	api.crearAPIKey(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d want 201", rec.Code)
	}
	if store.creado == nil || store.creado.RateLimitPerMin != 60 {
		t.Fatalf("creado=%+v", store.creado)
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
