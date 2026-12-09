package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Scopes de una API key. La key nunca hereda permisos de administrador: solo
// puede ejecutar las operaciones incluidas aquí.
const (
	ScopeComprobantesWrite = "comprobantes:write"
	ScopeComprobantesRead  = "comprobantes:read"
	ScopeCatalogoRead      = "catalogo:read"
	ScopeCatalogoWrite     = "catalogo:write"
	ScopeClientesWrite     = "clientes:write"
	ScopeClientesRead      = "clientes:read"
)

var scopesValidos = map[string]struct{}{
	ScopeComprobantesWrite: {},
	ScopeComprobantesRead:  {},
	ScopeCatalogoRead:      {},
	ScopeCatalogoWrite:     {},
	ScopeClientesWrite:     {},
	ScopeClientesRead:      {},
}

// ScopesNegocio son los scopes que cubren el uso normal de un ecommerce.
func ScopesNegocio() []string {
	return []string{
		ScopeComprobantesWrite, ScopeComprobantesRead,
		ScopeCatalogoRead, ScopeCatalogoWrite,
		ScopeClientesWrite, ScopeClientesRead,
	}
}

func ScopesValidos() []string {
	out := make([]string, 0, len(scopesValidos))
	for scope := range scopesValidos {
		out = append(out, scope)
	}
	sort.Strings(out)
	return out
}

// ValidarScopes normaliza y valida la lista. Exige al menos un scope y no
// acepta duplicados ni valores desconocidos.
func ValidarScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return nil, fmt.Errorf("se requiere al menos un scope")
	}
	vistos := make(map[string]struct{}, len(scopes))
	out := make([]string, 0, len(scopes))
	for _, raw := range scopes {
		scope := strings.TrimSpace(raw)
		if scope == "" {
			return nil, fmt.Errorf("scope vacio")
		}
		if _, ok := scopesValidos[scope]; !ok {
			return nil, fmt.Errorf("scope invalido: %s", scope)
		}
		if _, repetido := vistos[scope]; repetido {
			continue
		}
		vistos[scope] = struct{}{}
		out = append(out, scope)
	}
	sort.Strings(out)
	return out, nil
}

type APIKeyInfo struct {
	ID                string     `json:"id"`
	EmpresaID         string     `json:"empresa_id"`
	Nombre            string     `json:"nombre"`
	KeyPrefix         string     `json:"key_prefix"`
	Scopes            []string   `json:"scopes"`
	RateLimitPerMin   int        `json:"rate_limit_per_min"`
	DailyRequestLimit int        `json:"daily_request_limit"`
	WebhookURL        string     `json:"webhook_url,omitempty"`
	WebhookEvents     []string   `json:"webhook_events,omitempty"`
	WebhookActivo     bool       `json:"webhook_activo"`
	Activo            bool       `json:"activo"`
	CreadoPor         *string    `json:"creado_por,omitempty"`
	CreadoPorEmail    string     `json:"creado_por_email,omitempty"`
	CreadoEn          time.Time  `json:"creado_en"`
	UltimoUsoEn       *time.Time `json:"ultimo_uso_en,omitempty"`
}

// TieneScope responde si la key incluye el scope pedido.
func (k APIKeyInfo) TieneScope(scope string) bool {
	if scope == "" {
		return true
	}
	for _, actual := range k.Scopes {
		if actual == scope {
			return true
		}
	}
	return false
}

type APIKeyStore interface {
	ObtenerPorHash(ctx context.Context, hash string) (*APIKeyInfo, error)
	MarcarUso(ctx context.Context, id string) error
}

func HashAPIKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func GenerateAPIKey() (key, hash string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate api key: %w", err)
	}
	key = "ff_" + hex.EncodeToString(raw)
	return key, HashAPIKey(key), nil
}
