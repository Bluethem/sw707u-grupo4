package auth

import (
	"context"
	"time"
)

// UsoDia es el consumo diario de una API key.
type UsoDia struct {
	Requests int64 `json:"requests"`
	S2xx     int64 `json:"2xx"`
	S4xx     int64 `json:"4xx"`
	S5xx     int64 `json:"5xx"`
	S429     int64 `json:"429"`
}

// UsoStore lleva la cuota diaria y las métricas de consumo por API key.
// TomarCuota es atómico: incrementa el contador y responde si la petición
// sigue dentro del límite. El Retry-After se calcula hasta la próxima
// medianoche UTC.
type UsoStore interface {
	TomarCuota(ctx context.Context, keyID string, limite int) (permitido bool, retry time.Duration, err error)
	Registrar(ctx context.Context, keyID string, status int) error
	Leer(ctx context.Context, keyID string, dia time.Time) (UsoDia, error)
}
