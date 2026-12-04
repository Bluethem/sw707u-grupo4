package app

import (
	"context"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
)

// ProductoConsulta resuelve productos del catálogo del tenant para emisión.
type ProductoConsulta interface {
	ObtenerParaEmision(ctx context.Context, empresaID, productoID string) (ports.ProductoEmision, error)
}
