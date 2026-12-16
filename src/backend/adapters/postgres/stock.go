package postgres

import (
	"context"
	"fmt"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Stock struct {
	pool *pgxpool.Pool
}

func NewStock() *Stock {
	return &Stock{}
}

// NewStockReposicion crea el adaptador que usa el worker para devolver stock.
func NewStockReposicion(pool *pgxpool.Pool) *Stock {
	return &Stock{pool: pool}
}

func (s *Stock) Descontar(ctx context.Context, transaction ports.Tx, empresaID, comprobanteID string, lineas []ports.StockLinea) error {
	tx, err := unwrapTx(transaction)
	if err != nil {
		return err
	}
	// Un producto puede venir en varias líneas: se agrupa para dejar un solo
	// movimiento por producto y comprobante.
	porProducto := map[string]int64{}
	orden := []string{}
	for _, linea := range lineas {
		if _, ok := porProducto[linea.ProductoID]; !ok {
			orden = append(orden, linea.ProductoID)
		}
		porProducto[linea.ProductoID] += linea.Cantidad
	}
	for _, productoID := range orden {
		cantidad := porProducto[productoID]
		tag, err := tx.Exec(ctx, `
			UPDATE productos_stock
			SET cantidad = cantidad - $1
			WHERE empresa_id = $2 AND producto_id = $3 AND cantidad >= $1`,
			cantidad, empresaID, productoID,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrStockInsuficiente
		}
		if comprobanteID == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_movimientos (empresa_id, producto_id, tipo, cantidad, motivo, comprobante_id)
			SELECT $1, $2, 'venta', $3, 'Venta ' || serie || '-' || numero, $4
			FROM comprobantes WHERE id = $4
			ON CONFLICT (comprobante_id, producto_id, tipo) WHERE comprobante_id IS NOT NULL DO NOTHING`,
			empresaID, productoID, cantidad, comprobanteID,
		); err != nil {
			return fmt.Errorf("registrar movimiento de venta: %w", err)
		}
	}
	return nil
}

// Reponer devuelve al almacén las cantidades de un comprobante (anulado o
// nota de crédito aceptada) de los productos que controlan stock. Inserta un
// movimiento "devolucion" por producto y suma el stock en la misma sentencia;
// el índice único (comprobante, producto, tipo) impide reponer dos veces.
func (s *Stock) Reponer(ctx context.Context, comprobanteID, motivo string) error {
	if s.pool == nil {
		return fmt.Errorf("reponer stock: pool no configurado")
	}
	_, err := s.pool.Exec(ctx, `
		WITH lineas AS (
			SELECT c.empresa_id, l.producto_id, sum(l.cantidad) AS cantidad
			FROM comprobante_lineas l
			JOIN comprobantes c ON c.id = l.comprobante_id
			JOIN productos p ON p.id = l.producto_id AND p.empresa_id = c.empresa_id AND p.controla_stock
			WHERE c.id = $1 AND l.producto_id <> ''
			GROUP BY c.empresa_id, l.producto_id
		), movs AS (
			INSERT INTO stock_movimientos (empresa_id, producto_id, tipo, cantidad, motivo, comprobante_id)
			SELECT empresa_id, producto_id, 'devolucion', cantidad, $2, $1 FROM lineas
			ON CONFLICT (comprobante_id, producto_id, tipo) WHERE comprobante_id IS NOT NULL DO NOTHING
			RETURNING empresa_id, producto_id, cantidad
		)
		INSERT INTO productos_stock (empresa_id, producto_id, cantidad)
		SELECT empresa_id, producto_id, cantidad FROM movs
		ON CONFLICT (empresa_id, producto_id) DO UPDATE
		SET cantidad = productos_stock.cantidad + EXCLUDED.cantidad`,
		comprobanteID, motivo,
	)
	if err != nil {
		return fmt.Errorf("reponer stock de %s: %w", comprobanteID, err)
	}
	return nil
}

var _ ports.StockReposicion = (*Stock)(nil)
