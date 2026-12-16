package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/jackc/pgx/v5"
)

// OrigenNotaCredito bloquea el comprobante a acreditar (FOR UPDATE) y suma lo
// que ya acreditaron sus notas de crédito no rechazadas, por línea original.
func (r *Comprobante) OrigenNotaCredito(ctx context.Context, transaction ports.Tx, empresaID, comprobanteID string) (*ports.NotaCreditoOrigen, error) {
	tx, err := unwrapTx(transaction)
	if err != nil {
		return nil, err
	}
	c, err := scanComprobante(tx.QueryRow(ctx, `
		SELECT id, empresa_id, tipo, serie, numero, estado,
		       cliente_tipo, cliente_numero, cliente_razon,
		       `+columnasComprobanteExtra+`
		FROM comprobantes
		WHERE id = $1 AND empresa_id = $2
		FOR UPDATE`,
		comprobanteID, empresaID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("obtener comprobante a acreditar: %w", err)
	}
	if c, err = loadLineas(ctx, tx, c); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT l.ref_linea_id, sum(l.cantidad)
		FROM comprobante_lineas l
		JOIN comprobantes n ON n.id = l.comprobante_id
		WHERE n.ref_comprobante_id = $1 AND n.tipo = 'nota_credito'
		  AND n.estado NOT IN ('RECHAZADO', 'ANULADA')
		  AND l.ref_linea_id IS NOT NULL
		GROUP BY l.ref_linea_id`,
		comprobanteID,
	)
	if err != nil {
		return nil, fmt.Errorf("sumar lo acreditado: %w", err)
	}
	defer rows.Close()
	acreditado := map[int64]int64{}
	for rows.Next() {
		var linea, cantidad int64
		if err := rows.Scan(&linea, &cantidad); err != nil {
			return nil, err
		}
		acreditado[linea] = cantidad
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &ports.NotaCreditoOrigen{Comprobante: c, Acreditado: acreditado}, nil
}

// NotaCreditoResumen es una nota de crédito vista desde su comprobante original.
type NotaCreditoResumen struct {
	ID     string
	Serie  string
	Numero int64
	Estado domain.EstadoComprobante
	Motivo string
	Total  string
}

// NotasCreditoDe lista las notas de crédito que modifican un comprobante.
func (r *ComprobanteQuery) NotasCreditoDe(ctx context.Context, empresaID, comprobanteID string) ([]NotaCreditoResumen, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, serie, numero, estado, nc_motivo, total::text
		FROM comprobantes
		WHERE empresa_id = $1 AND ref_comprobante_id = $2 AND tipo = 'nota_credito'
		ORDER BY creado_en`,
		empresaID, comprobanteID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar notas de credito: %w", err)
	}
	defer rows.Close()
	items := []NotaCreditoResumen{}
	for rows.Next() {
		var n NotaCreditoResumen
		if err := rows.Scan(&n.ID, &n.Serie, &n.Numero, &n.Estado, &n.Motivo, &n.Total); err != nil {
			return nil, err
		}
		items = append(items, n)
	}
	return items, rows.Err()
}

// AcreditadoPorLinea suma lo acreditado por las notas vigentes de un comprobante.
func (r *ComprobanteQuery) AcreditadoPorLinea(ctx context.Context, comprobanteID string) (map[int64]int64, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT l.ref_linea_id, sum(l.cantidad)
		FROM comprobante_lineas l JOIN comprobantes n ON n.id = l.comprobante_id
		WHERE n.ref_comprobante_id = $1 AND n.tipo = 'nota_credito'
		  AND n.estado NOT IN ('RECHAZADO', 'ANULADA') AND l.ref_linea_id IS NOT NULL
		GROUP BY l.ref_linea_id`, comprobanteID)
	if err != nil {
		return nil, fmt.Errorf("acreditado por linea: %w", err)
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var linea, cantidad int64
		if err := rows.Scan(&linea, &cantidad); err != nil {
			return nil, err
		}
		out[linea] = cantidad
	}
	return out, rows.Err()
}

// TieneNotasCredito indica si el comprobante tiene notas de crédito vigentes
// (no rechazadas): en ese caso ya no se puede anular con baja, porque la
// devolución de stock se duplicaría.
func (r *ComprobanteQuery) TieneNotasCredito(ctx context.Context, empresaID, comprobanteID string) (bool, error) {
	var existe bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM comprobantes
			WHERE empresa_id = $1 AND ref_comprobante_id = $2 AND tipo = 'nota_credito'
			  AND estado NOT IN ('RECHAZADO', 'ANULADA'))`,
		empresaID, comprobanteID,
	).Scan(&existe)
	if err != nil {
		return false, fmt.Errorf("buscar notas de credito: %w", err)
	}
	return existe, nil
}

// GuardarRespuestaSunat guarda el código y el mensaje de la última respuesta
// de SUNAT (constancia de recepción o error) del comprobante.
func (r *ComprobanteQuery) GuardarRespuestaSunat(ctx context.Context, id, codigo, mensaje string) error {
	if len(mensaje) > 1000 {
		mensaje = mensaje[:1000]
	}
	_, err := r.pool.Exec(ctx, `UPDATE comprobantes SET sunat_codigo = $2, sunat_mensaje = $3 WHERE id = $1`,
		id, codigo, mensaje)
	if err != nil {
		return fmt.Errorf("guardar respuesta sunat: %w", err)
	}
	return nil
}

var _ ports.NotaCreditoRepository = (*Comprobante)(nil)
