package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

type APIKeyInfo struct {
	ID              string     `json:"id"`
	EmpresaID       string     `json:"empresa_id"`
	Nombre          string     `json:"nombre"`
	KeyPrefix       string     `json:"key_prefix"`
	RateLimitPerMin int        `json:"rate_limit_per_min"`
	Activo          bool       `json:"activo"`
	CreadoEn        time.Time  `json:"creado_en"`
	UltimoUsoEn     *time.Time `json:"ultimo_uso_en,omitempty"`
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
