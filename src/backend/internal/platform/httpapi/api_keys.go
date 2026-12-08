package httpapi

import (
	"context"
	"net/http"
	"strings"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/google/uuid"
)

type APIKeysStore interface {
	platformauth.APIKeyStore
	Crear(ctx context.Context, info platformauth.APIKeyInfo, keyHash string) (platformauth.APIKeyInfo, error)
	Listar(ctx context.Context, empresaID string) ([]platformauth.APIKeyInfo, error)
	Desactivar(ctx context.Context, empresaID, id string) error
}

func (a *API) authenticate(sessionAuth func(http.Handler) http.Handler, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimSpace(r.Header.Get("X-API-Key"))
		if key == "" {
			sessionAuth(next).ServeHTTP(w, r)
			return
		}
		if a.apiKeys == nil {
			writeError(w, http.StatusUnauthorized, "api key invalida")
			return
		}
		info, err := a.apiKeys.ObtenerPorHash(r.Context(), platformauth.HashAPIKey(key))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "error interno")
			return
		}
		if info == nil || !info.Activo {
			writeError(w, http.StatusUnauthorized, "api key invalida")
			return
		}
		_ = a.apiKeys.MarcarUso(r.Context(), info.ID)
		user := platformauth.User{
			ID: "api:" + info.ID, EmpresaID: info.EmpresaID, Rol: platformauth.RolAdministrador,
		}
		next.ServeHTTP(w, r.WithContext(platformauth.WithUser(r.Context(), user)))
	})
}

func (a *API) listarAPIKeys(w http.ResponseWriter, r *http.Request) {
	if a.apiKeys == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	keys, err := a.apiKeys.Listar(r.Context(), current.EmpresaID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, keys)
}

func (a *API) crearAPIKey(w http.ResponseWriter, r *http.Request) {
	if a.apiKeys == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		Nombre          string `json:"nombre"`
		RateLimitPerMin int    `json:"rate_limit_per_min"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}

	key, hash, err := platformauth.GenerateAPIKey()
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if input.RateLimitPerMin <= 0 {
		input.RateLimitPerMin = 60
	}
	current, _ := platformauth.UserFromContext(r.Context())
	created, err := a.apiKeys.Crear(r.Context(), platformauth.APIKeyInfo{
		ID:              uuid.NewString(),
		EmpresaID:       current.EmpresaID,
		Nombre:          strings.TrimSpace(input.Nombre),
		KeyPrefix:       key[:8],
		RateLimitPerMin: input.RateLimitPerMin,
		Activo:          true,
	}, hash)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                 created.ID,
		"nombre":             created.Nombre,
		"key_prefix":         created.KeyPrefix,
		"rate_limit_per_min": created.RateLimitPerMin,
		"activo":             created.Activo,
		"creado_en":          created.CreadoEn,
		"key":                key,
	})
}

func (a *API) desactivarAPIKey(w http.ResponseWriter, r *http.Request) {
	if a.apiKeys == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	if err := a.apiKeys.Desactivar(r.Context(), current.EmpresaID, r.PathValue("id")); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
