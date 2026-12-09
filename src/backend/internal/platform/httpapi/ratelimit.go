package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

type RateLimiter interface {
	Permitir(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error)
}

func (a *API) limitByIP(scope string, limit int, next http.Handler) http.Handler {
	return a.limit(scope, limit, func(r *http.Request) string {
		return "ip:" + clientIP(r)
	}, next)
}

func (a *API) limitByEmpresa(scope string, limit int, next http.Handler) http.Handler {
	return a.limit(scope, limit, func(r *http.Request) string {
		user, ok := platformauth.UserFromContext(r.Context())
		if !ok || user.EmpresaID == "" {
			return "anon"
		}
		return "empresa:" + user.EmpresaID
	}, next)
}

// limitByUsuario aísla el límite de la UI por persona: dos usuarios de la
// misma empresa no se consumen el cupo entre sí.
func (a *API) limitByUsuario(scope string, limit int, next http.Handler) http.Handler {
	return a.limit(scope, limit, func(r *http.Request) string {
		user, ok := platformauth.UserFromContext(r.Context())
		if !ok || user.ID == "" {
			return "anon"
		}
		return "usuario:" + user.ID
	}, next)
}

func (a *API) limit(scope string, limit int, keyFn func(*http.Request) string, next http.Handler) http.Handler {
	if a.rateLimiter == nil || limit <= 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok, retry, err := a.rateLimiter.Permitir(r.Context(), scope+":"+keyFn(r), limit, time.Minute)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		if !ok {
			seconds := int(retry.Seconds())
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			writeError(w, http.StatusTooManyRequests, "demasiadas solicitudes, intenta mas tarde")
			return
		}
		next.ServeHTTP(w, r)
	})
}
