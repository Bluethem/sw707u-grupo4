package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// MetricsRepository agrega contadores diarios por empresa para el dashboard
// de consumo del portal de desarrolladores.
type MetricsRepository struct {
	pool *pgxpool.Pool
}

func NewMetricsRepository(pool *pgxpool.Pool) *MetricsRepository {
	return &MetricsRepository{pool: pool}
}

func (r *MetricsRepository) ComprobantesDelDia(ctx context.Context, empresaID string, desde, hasta time.Time) (int64, error) {
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM comprobantes
		WHERE empresa_id = $1 AND creado_en >= $2 AND creado_en < $3`,
		empresaID, desde, hasta,
	).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("contar comprobantes del dia: %w", err)
	}
	return total, nil
}

// EnviosSunatDelDia cuenta los trabajos de envío encolados hoy. El esquema no
// guarda la hora de aceptación, así que se usa el encolado como proxy.
func (r *MetricsRepository) EnviosSunatDelDia(ctx context.Context, empresaID string, desde, hasta time.Time) (int64, error) {
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM outbox_envios o
		JOIN comprobantes c ON c.id = o.comprobante_id
		WHERE c.empresa_id = $1
		  AND o.tipo_trabajo = 'envio_comprobante'
		  AND o.creado_en >= $2 AND o.creado_en < $3`,
		empresaID, desde, hasta,
	).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("contar envios sunat del dia: %w", err)
	}
	return total, nil
}
