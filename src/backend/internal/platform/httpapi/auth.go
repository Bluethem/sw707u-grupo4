package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

// authz acepta API key o sesión. Con key exige el scope indicado y aplica
// cuota/rate limit por key; sin key aplica el guard de roles de sesión.
func (a *API) authz(scope string, roles []string, next http.Handler) http.Handler {
	sessionNext := a.sessionAuth(roles, next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimSpace(r.Header.Get("X-API-Key")) != "" {
			a.serveAPIKey(w, r, scope, next)
			return
		}
		sessionNext.ServeHTTP(w, r)
	})
}

// authzKeyOnly deja pasar únicamente credenciales de máquina.
func (a *API) authzKeyOnly(scope string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimSpace(r.Header.Get("X-API-Key")) == "" {
			writeError(w, http.StatusUnauthorized, "api key requerida")
			return
		}
		a.serveAPIKey(w, r, scope, next)
	})
}

func (a *API) sessionAuth(roles []string, next http.Handler) http.Handler {
	guard := platformauth.RequireRole(roles...)
	return platformauth.Authenticate(a.lookupSession)(
		a.limitByUsuario("api", a.rateLimitPerMin, guard(next)),
	)
}

// sessionSinLimite se usa solo para endpoints de identidad que el frontend
// necesita en cada navegación (/auth/me) o al cerrar sesión.
func (a *API) sessionSinLimite(authOnly func(http.Handler) http.Handler, roles []string, next http.Handler) http.Handler {
	return authOnly(platformauth.RequireRole(roles...)(next))
}

func (a *API) serveAPIKey(w http.ResponseWriter, r *http.Request, scope string, next http.Handler) {
	if a.apiKeys == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	key := strings.TrimSpace(r.Header.Get("X-API-Key"))
	info, err := a.apiKeys.ObtenerPorHash(r.Context(), platformauth.HashAPIKey(key))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	if info == nil || !info.Activo {
		writeError(w, http.StatusUnauthorized, "api key invalida")
		return
	}
	if !info.TieneScope(scope) {
		writeError(w, http.StatusForbidden, "scope insuficiente")
		return
	}

	if a.uso != nil {
		permitido, retry, err := a.uso.TomarCuota(r.Context(), info.ID, info.DailyRequestLimit)
		if err == nil && !permitido {
			_ = a.uso.Registrar(r.Context(), info.ID, http.StatusTooManyRequests)
			writeRetryAfter(w, retry)
			writeError(w, http.StatusTooManyRequests, "cuota diaria excedida")
			return
		}
	}

	if a.rateLimiter != nil && info.RateLimitPerMin > 0 {
		permitido, retry, err := a.rateLimiter.Permitir(
			r.Context(), "key:"+info.ID, info.RateLimitPerMin, time.Minute,
		)
		if err == nil && !permitido {
			if a.uso != nil {
				_ = a.uso.Registrar(r.Context(), info.ID, http.StatusTooManyRequests)
			}
			writeRetryAfter(w, retry)
			writeError(w, http.StatusTooManyRequests, "demasiadas solicitudes, intenta mas tarde")
			return
		}
	}

	_ = a.apiKeys.MarcarUso(r.Context(), info.ID)
	user := platformauth.User{
		ID:        "api:" + info.ID,
		EmpresaID: info.EmpresaID,
		Rol:       platformauth.RolIntegracion,
		APIKeyID:  info.ID,
		Scopes:    info.Scopes,
	}
	recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	next.ServeHTTP(recorder, r.WithContext(platformauth.WithUser(r.Context(), user)))
	if a.uso != nil {
		_ = a.uso.Registrar(r.Context(), info.ID, recorder.Status())
	}
}

func writeRetryAfter(w http.ResponseWriter, retry time.Duration) {
	seconds := int(retry.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
}

// statusRecorder captura el status real del handler para clasificar el
// consumo (2xx/4xx/5xx) después de responder.
type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if !r.wrote {
		r.status = status
		r.wrote = true
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if !r.wrote {
		r.status = http.StatusOK
		r.wrote = true
	}
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Status() int {
	return r.status
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
