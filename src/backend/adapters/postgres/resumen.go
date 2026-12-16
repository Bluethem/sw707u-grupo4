package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ResumenRepository struct {
	pool *pgxpool.Pool
}

func NewResumenRepository(pool *pgxpool.Pool) *ResumenRepository {
	return &ResumenRepository{pool: pool}
}

func (r *ResumenRepository) List(ctx context.Context, empresaID string) ([]domain.ResumenDiario, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, empresa_id, fecha, correlativo, estado, ticket, generado, sunat_codigo, sunat_mensaje, creado_en
		FROM resumenes_diarios
		WHERE empresa_id = $1
		ORDER BY fecha DESC, correlativo DESC`,
		empresaID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar resumenes: %w", err)
	}
	defer rows.Close()

	var items []domain.ResumenDiario
	for rows.Next() {
		item, err := scanResumenHeader(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer resumenes: %w", err)
	}
	if err := r.attachComprobantes(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *ResumenRepository) GetByID(ctx context.Context, empresaID, id string) (*domain.ResumenDiario, error) {
	resumen, err := scanResumenHeader(r.pool.QueryRow(ctx, `
		SELECT id, empresa_id, fecha, correlativo, estado, ticket, generado, sunat_codigo, sunat_mensaje, creado_en
		FROM resumenes_diarios
		WHERE id = $1 AND empresa_id = $2`,
		id, empresaID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("obtener resumen: %w", err)
	}
	items := []domain.ResumenDiario{resumen}
	if err := r.attachComprobantes(ctx, items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

func (r *ResumenRepository) BoletasInformables(
	ctx context.Context,
	transaction ports.Tx,
	empresaID string,
	fecha time.Time,
) ([]ports.BoletaInformable, error) {
	tx, err := unwrapTx(transaction)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT c.id, c.estado
		FROM comprobantes c
		WHERE c.empresa_id = $1
		  AND c.tipo = 'boleta'
		  AND (c.creado_en AT TIME ZONE 'America/Lima')::date = $2::date
		  AND c.estado IN ('ACEPTADO', 'PENDIENTE', 'ENVIADO', 'PENDIENTE_BAJA')
		  AND NOT EXISTS (
		    SELECT 1
		    FROM resumen_comprobantes rc
		    JOIN resumenes_diarios rd ON rd.id = rc.resumen_id
		    WHERE rc.comprobante_id = c.id AND rd.estado = 'ACEPTADO'
		  )
		ORDER BY c.creado_en, c.id`,
		empresaID, fecha,
	)
	if err != nil {
		return nil, fmt.Errorf("boletas informables: %w", err)
	}
	defer rows.Close()

	var items []ports.BoletaInformable
	for rows.Next() {
		var item ports.BoletaInformable
		var estado string
		if err := rows.Scan(&item.ID, &estado); err != nil {
			return nil, fmt.Errorf("leer boleta informable: %w", err)
		}
		item.Estado = domain.EstadoComprobante(estado)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer boletas informables: %w", err)
	}
	return items, nil
}

func (r *ResumenRepository) NextCorrelativo(
	ctx context.Context,
	transaction ports.Tx,
	empresaID string,
	_ time.Time,
) (int, error) {
	tx, err := unwrapTx(transaction)
	if err != nil {
		return 0, err
	}
	var next int
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(correlativo), 0) + 1
		FROM resumenes_diarios
		WHERE empresa_id = $1
		  AND generado = (now() AT TIME ZONE 'America/Lima')::date`,
		empresaID,
	).Scan(&next)
	if err != nil {
		return 0, fmt.Errorf("correlativo resumen: %w", err)
	}
	return next, nil
}

func (r *ResumenRepository) Insert(ctx context.Context, transaction ports.Tx, resumen *domain.ResumenDiario) error {
	tx, err := unwrapTx(transaction)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO resumenes_diarios (id, empresa_id, fecha, correlativo, estado, ticket)
		VALUES ($1, $2, $3::date, $4, $5, $6)`,
		resumen.ID, resumen.EmpresaID, resumen.Fecha, resumen.Correlativo, resumen.Estado, resumen.Ticket,
	)
	if err != nil {
		return fmt.Errorf("insert resumen: %w", err)
	}
	for _, item := range resumen.Comprobantes {
		_, err = tx.Exec(ctx, `
			INSERT INTO resumen_comprobantes (resumen_id, comprobante_id, anulado)
			VALUES ($1, $2, $3)`,
			resumen.ID, item.ComprobanteID, item.Anulado,
		)
		if err != nil {
			return fmt.Errorf("insert resumen comprobante: %w", err)
		}
	}
	return nil
}

func (r *ResumenRepository) GetWorkerData(
	ctx context.Context,
	resumenID string,
) (*domain.ResumenDiario, []ports.ResumenWorkerItem, error) {
	resumen, err := scanResumenHeader(r.pool.QueryRow(ctx, `
		SELECT id, empresa_id, fecha, correlativo, estado, ticket, generado, sunat_codigo, sunat_mensaje, creado_en
		FROM resumenes_diarios WHERE id = $1`, resumenID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, fmt.Errorf("resumen %q no encontrado", resumenID)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("resumen worker: %w", err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT rc.comprobante_id, rc.anulado
		FROM resumen_comprobantes rc
		JOIN comprobantes c ON c.id = rc.comprobante_id
		WHERE rc.resumen_id = $1
		ORDER BY c.serie, c.numero`,
		resumenID,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("items resumen worker: %w", err)
	}
	defer rows.Close()
	var items []ports.ResumenWorkerItem
	for rows.Next() {
		var item ports.ResumenWorkerItem
		if err := rows.Scan(&item.ComprobanteID, &item.Anulado); err != nil {
			return nil, nil, fmt.Errorf("leer item resumen worker: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("recorrer items resumen worker: %w", err)
	}
	return &resumen, items, nil
}

func (r *ResumenRepository) GuardarRespuesta(ctx context.Context, resumenID, codigo, mensaje string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE resumenes_diarios SET sunat_codigo = $2, sunat_mensaje = $3 WHERE id = $1`,
		resumenID, codigo, mensaje,
	)
	if err != nil {
		return fmt.Errorf("guardar respuesta resumen: %w", err)
	}
	return nil
}

func (r *ResumenRepository) UpdateEstado(
	ctx context.Context,
	resumenID string,
	estado domain.EstadoResumen,
	ticket string,
) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE resumenes_diarios SET estado = $2, ticket = $3 WHERE id = $1`,
		resumenID, estado, ticket,
	)
	if err != nil {
		return fmt.Errorf("actualizar estado resumen: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("resumen %q no encontrado", resumenID)
	}
	return nil
}

func (r *ResumenRepository) attachComprobantes(ctx context.Context, items []domain.ResumenDiario) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	index := make(map[string]int, len(items))
	for i := range items {
		ids[i] = items[i].ID
		index[items[i].ID] = i
		items[i].Comprobantes = []domain.ResumenComprobanteItem{}
	}
	rows, err := r.pool.Query(ctx, `
		SELECT rc.resumen_id, rc.comprobante_id, rc.anulado,
		       c.tipo, c.serie, c.numero, c.estado
		FROM resumen_comprobantes rc
		JOIN comprobantes c ON c.id = rc.comprobante_id
		WHERE rc.resumen_id = ANY($1)
		ORDER BY c.serie, c.numero, c.id`,
		ids,
	)
	if err != nil {
		return fmt.Errorf("listar comprobantes de resumenes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var resumenID, tipo, estado string
		var item domain.ResumenComprobanteItem
		if err := rows.Scan(
			&resumenID, &item.ComprobanteID, &item.Anulado,
			&tipo, &item.Serie, &item.Numero, &estado,
		); err != nil {
			return fmt.Errorf("leer comprobante resumen: %w", err)
		}
		item.Tipo = domain.TipoComprobante(tipo)
		item.Estado = domain.EstadoComprobante(estado)
		i, ok := index[resumenID]
		if !ok {
			continue
		}
		items[i].Comprobantes = append(items[i].Comprobantes, item)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("recorrer comprobantes resumen: %w", err)
	}
	return nil
}

type resumenHeaderScanner interface {
	Scan(dest ...any) error
}

func scanResumenHeader(s resumenHeaderScanner) (domain.ResumenDiario, error) {
	var resumen domain.ResumenDiario
	var estado string
	if err := s.Scan(
		&resumen.ID, &resumen.EmpresaID, &resumen.Fecha, &resumen.Correlativo,
		&estado, &resumen.Ticket, &resumen.Generado,
		&resumen.SunatCodigo, &resumen.SunatMensaje, &resumen.CreadoEn,
	); err != nil {
		return domain.ResumenDiario{}, err
	}
	resumen.Estado = domain.EstadoResumen(estado)
	return resumen, nil
}
