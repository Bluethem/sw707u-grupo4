package postgres

import (
	"context"
	"errors"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ProductoEmisionConsulta struct {
	pool *pgxpool.Pool
}

func NewProductoEmisionConsulta(pool *pgxpool.Pool) *ProductoEmisionConsulta {
	return &ProductoEmisionConsulta{pool: pool}
}

func (c *ProductoEmisionConsulta) ObtenerParaEmision(
	ctx context.Context,
	empresaID, productoID string,
) (ports.ProductoEmision, error) {
	var p ports.ProductoEmision
	err := c.pool.QueryRow(ctx, `
		SELECT codigo, descripcion, unidad, precio, afectacion, controla_stock, activo
		FROM productos
		WHERE empresa_id = $1 AND id = $2`,
		empresaID, productoID,
	).Scan(&p.Codigo, &p.Descripcion, &p.Unidad, &p.Precio, &p.Afectacion, &p.ControlaStock, &p.Activo)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ProductoEmision{}, domain.ErrProductoNoEncontrado
	}
	if err != nil {
		return ports.ProductoEmision{}, err
	}
	return p, nil
}
