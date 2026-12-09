package httpapi

import (
	"context"
	"net/http"
	"time"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

// MetricsStore agrega los contadores diarios por empresa que no viven en Redis.
type MetricsStore interface {
	ComprobantesDelDia(ctx context.Context, empresaID string, desde, hasta time.Time) (int64, error)
	EnviosSunatDelDia(ctx context.Context, empresaID string, desde, hasta time.Time) (int64, error)
}

func (a *API) obtenerConsumo(w http.ResponseWriter, r *http.Request) {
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

	ahora := time.Now().UTC()
	desde := time.Date(ahora.Year(), ahora.Month(), ahora.Day(), 0, 0, 0, 0, time.UTC)
	hasta := desde.Add(24 * time.Hour)

	consumo := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		uso := platformauth.UsoDia{}
		if a.uso != nil {
			if leido, err := a.uso.Leer(r.Context(), key.ID, ahora); err == nil {
				uso = leido
			}
		}
		consumo = append(consumo, map[string]any{
			"id":                  key.ID,
			"nombre":              key.Nombre,
			"key_prefix":          key.KeyPrefix,
			"scopes":              key.Scopes,
			"rate_limit_per_min":  key.RateLimitPerMin,
			"daily_request_limit": key.DailyRequestLimit,
			"activo":              key.Activo,
			"ultimo_uso_en":       key.UltimoUsoEn,
			"uso":                 uso,
		})
	}

	empresa := map[string]any{
		"comprobantes_emitidos": int64(0),
		"envios_sunat":          int64(0),
	}
	if a.metrics != nil {
		if total, err := a.metrics.ComprobantesDelDia(r.Context(), current.EmpresaID, desde, hasta); err == nil {
			empresa["comprobantes_emitidos"] = total
		}
		if total, err := a.metrics.EnviosSunatDelDia(r.Context(), current.EmpresaID, desde, hasta); err == nil {
			empresa["envios_sunat"] = total
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"fecha":   desde.Format("2006-01-02"),
		"keys":    consumo,
		"empresa": empresa,
	})
}
