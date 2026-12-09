package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestMetricsRepository_ContadoresDelDia(t *testing.T) {
	ctx := context.Background()
	pool := newComprobanteTestPool(t, ctx)
	repo := NewMetricsRepository(pool)

	empresaID := uuid.NewString()
	if _, err := pool.Exec(ctx,
		`INSERT INTO empresas (id, ruc, razon_social) VALUES ($1, $2, $3)`,
		empresaID, rucUnico(t, empresaID), "Metricas SA",
	); err != nil {
		t.Fatalf("insertar empresa: %v", err)
	}

	ahora := time.Now().UTC()
	desde := time.Date(ahora.Year(), ahora.Month(), ahora.Day(), 0, 0, 0, 0, time.UTC)
	hasta := desde.Add(24 * time.Hour)

	crearComprobante := func(id string, numero int64, creado time.Time) {
		t.Helper()
		if _, err := pool.Exec(ctx, `
			INSERT INTO comprobantes
				(id, empresa_id, tipo, serie, numero, estado, valor_venta, igv, total, idempotency_key, creado_en)
			VALUES ($1, $2, 'boleta', 'B001', $3, 'PENDIENTE', 100, 18, 118, $4, $5)`,
			id, empresaID, numero, "key-"+id, creado,
		); err != nil {
			t.Fatalf("insertar comprobante: %v", err)
		}
	}

	idHoy := uuid.NewString()
	crearComprobante(idHoy, 1, ahora)
	crearComprobante(uuid.NewString(), 2, desde.Add(-48*time.Hour))

	if _, err := pool.Exec(ctx, `
		INSERT INTO outbox_envios (comprobante_id, tipo_trabajo, estado, creado_en)
		VALUES ($1, 'envio_comprobante', 'pending', $2)`,
		idHoy, ahora,
	); err != nil {
		t.Fatalf("insertar outbox: %v", err)
	}

	comprobantes, err := repo.ComprobantesDelDia(ctx, empresaID, desde, hasta)
	if err != nil {
		t.Fatalf("ComprobantesDelDia: %v", err)
	}
	if comprobantes != 1 {
		t.Fatalf("comprobantes=%d want 1", comprobantes)
	}

	envios, err := repo.EnviosSunatDelDia(ctx, empresaID, desde, hasta)
	if err != nil {
		t.Fatalf("EnviosSunatDelDia: %v", err)
	}
	if envios != 1 {
		t.Fatalf("envios=%d want 1", envios)
	}
}
