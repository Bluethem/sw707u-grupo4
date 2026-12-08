package sunat

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/config"
)

// TenantResolver construye un gateway SOAP por empresa con sus credenciales.
type TenantResolver struct {
	Repo            ports.SunatCredencialesRepository
	Fallback        ports.SunatGateway
	AllowProduction bool
	GlobalMaxPerMin int
	Limiter         ports.RateLimiter
	Namespace       string

	mu    sync.Mutex
	cache map[string]cachedGateway
}

type cachedGateway struct {
	version time.Time
	client  *Client
}

func (r *TenantResolver) GatewayFor(ctx context.Context, empresaID string) (ports.SunatGateway, error) {
	creds, err := r.Repo.Obtener(ctx, empresaID)
	if err != nil {
		return nil, err
	}
	if creds == nil || !creds.Activo {
		if r.Fallback != nil {
			return r.Fallback, nil
		}
		return nil, ports.ErrCredencialesNoConfiguradas
	}

	mode, endpoint, err := resolveEndpoint(creds.Env, r.AllowProduction)
	if err != nil {
		return nil, err
	}

	minInterval := creds.MinInterval
	if minInterval <= 0 {
		minInterval = 30 * time.Second
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cache == nil {
		r.cache = make(map[string]cachedGateway)
	}
	if cached, ok := r.cache[empresaID]; ok && cached.version.Equal(creds.ActualizadoEn) {
		return cached.client, nil
	}

	client := &Client{
		Endpoint:        endpoint,
		RUC:             creds.RUC,
		SOLUser:         creds.SOLUser,
		SOLPassword:     creds.SOLPassword,
		MinInterval:     minInterval,
		Mode:            mode,
		Limiter:         r.Limiter,
		MaxEnviosDia:    creds.MaxEnviosDia,
		GlobalMaxPerMin: r.GlobalMaxPerMin,
		Namespace:       r.Namespace,
	}
	r.cache[empresaID] = cachedGateway{version: creds.ActualizadoEn, client: client}
	return client, nil
}

func resolveEndpoint(env string, allowProduction bool) (mode, url string, err error) {
	switch strings.ToLower(strings.TrimSpace(env)) {
	case "beta", "test", "homologacion", "homologación":
		return "beta", config.DefaultSunatBetaURL, nil
	case "production", "prod":
		if !allowProduction {
			return "", "", fmt.Errorf("sunat: SUNAT_ENV=production requiere SUNAT_ALLOW_PRODUCTION=true")
		}
		return "production", config.DefaultSunatProdURL, nil
	default:
		return "", "", fmt.Errorf("sunat: ambiente %q inválido (use beta o production)", env)
	}
}

var _ ports.SunatGatewayResolver = (*TenantResolver)(nil)
