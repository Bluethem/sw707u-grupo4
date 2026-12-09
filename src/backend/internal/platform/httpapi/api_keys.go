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
		Nombre            string   `json:"nombre"`
		Scopes            []string `json:"scopes"`
		RateLimitPerMin   int      `json:"rate_limit_per_min"`
		DailyRequestLimit int      `json:"daily_request_limit"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	scopes, err := platformauth.ValidarScopes(input.Scopes)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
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
	if input.DailyRequestLimit <= 0 {
		input.DailyRequestLimit = 1000
	}
	current, _ := platformauth.UserFromContext(r.Context())
	actorID := current.ID
	created, err := a.apiKeys.Crear(r.Context(), platformauth.APIKeyInfo{
		ID:                uuid.NewString(),
		EmpresaID:         current.EmpresaID,
		Nombre:            strings.TrimSpace(input.Nombre),
		KeyPrefix:         key[:8],
		Scopes:            scopes,
		RateLimitPerMin:   input.RateLimitPerMin,
		DailyRequestLimit: input.DailyRequestLimit,
		Activo:            true,
		CreadoPor:         &actorID,
	}, hash)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                  created.ID,
		"nombre":              created.Nombre,
		"key_prefix":          created.KeyPrefix,
		"scopes":              created.Scopes,
		"rate_limit_per_min":  created.RateLimitPerMin,
		"daily_request_limit": created.DailyRequestLimit,
		"activo":              created.Activo,
		"creado_en":           created.CreadoEn,
		"key":                 key,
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
