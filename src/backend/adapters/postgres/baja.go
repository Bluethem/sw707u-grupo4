package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BajaRepository guarda las comunicaciones de baja (RA) de facturas.
type BajaRepository struct {
	pool *pgxpool.Pool
}

func NewBajaRepository(pool *pgxpool.Pool) *BajaRepository {
	return &BajaRepository{pool: pool}
}

const bajaColumnas = `id, empresa_id, comprobante_id, generado, correlativo, estado, ticket, sunat_codigo, sunat_mensaje`

func (r *BajaRepository) Vigente(ctx context.Context, empresaID, comprobanteID string, generado time.Time) (*domain.ComunicacionBaja, error) {
	if b, err := r.buscarVigente(ctx, comprobanteID); err != nil || b != nil {
		return b, err
	}
	dia := time.Date(generado.Year(), generado.Month(), generado.Day(), 0, 0, 0, 0, time.UTC)
	// Dos workers pueden competir por el mismo correlativo: el índice único
	// rechaza al segundo y se reintenta con el siguiente.
	for intento := 0; intento < 5; intento++ {
		_, err := r.pool.Exec(ctx, `
			INSERT INTO comunicaciones_baja (id, empresa_id, comprobante_id, generado, correlativo)
			SELECT $1, $2, $3, $4::date, COALESCE(MAX(correlativo), 0) + 1
			FROM comunicaciones_baja
			WHERE empresa_id = $2 AND generado = $4::date`,
			uuid.NewString(), empresaID, comprobanteID, dia,
		)
		if err == nil {
			return r.buscarVigente(ctx, comprobanteID)
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
			return nil, fmt.Errorf("crear comunicacion de baja: %w", err)
		}
		if b, err := r.buscarVigente(ctx, comprobanteID); err != nil || b != nil {
			return b, err
		}
	}
	return nil, fmt.Errorf("crear comunicacion de baja: correlativo en conflicto")
}

func (r *BajaRepository) buscarVigente(ctx context.Context, comprobanteID string) (*domain.ComunicacionBaja, error) {
	b, err := scanBaja(r.pool.QueryRow(ctx, `
		SELECT `+bajaColumnas+`
		FROM comunicaciones_baja
		WHERE comprobante_id = $1 AND estado IN ('PENDIENTE', 'ENVIADO')`,
		comprobanteID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("buscar comunicacion de baja: %w", err)
	}
	return b, nil
}

func (r *BajaRepository) Actualizar(ctx context.Context, b *domain.ComunicacionBaja) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE comunicaciones_baja
		SET estado = $2, ticket = $3, sunat_codigo = $4, sunat_mensaje = $5
		WHERE id = $1`,
		b.ID, b.Estado, b.Ticket, b.SunatCodigo, b.SunatMensaje,
	)
	if err != nil {
		return fmt.Errorf("actualizar comunicacion de baja: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("comunicacion de baja %q no encontrada", b.ID)
	}
	return nil
}

func scanBaja(row pgx.Row) (*domain.ComunicacionBaja, error) {
	var b domain.ComunicacionBaja
	var estado string
	if err := row.Scan(&b.ID, &b.EmpresaID, &b.ComprobanteID, &b.Generado, &b.Correlativo,
		&estado, &b.Ticket, &b.SunatCodigo, &b.SunatMensaje); err != nil {
		return nil, err
	}
	b.Estado = domain.EstadoResumen(estado)
	return &b, nil
}

var _ ports.BajaStore = (*BajaRepository)(nil)
