package domain

import "fmt"

type Afectacion string

const (
	AfectacionGravado   Afectacion = "gravado"
	AfectacionExonerado Afectacion = "exonerado"
	AfectacionInafecto  Afectacion = "inafecto"
)

type TipoComprobante string

const (
	TipoBoleta  TipoComprobante = "boleta"
	TipoFactura TipoComprobante = "factura"
	// TipoNotaCredito (catálogo 01: 07) acredita total o parcialmente una
	// factura o boleta aceptada: anulación de la operación o devolución.
	TipoNotaCredito TipoComprobante = "nota_credito"
)

var (
	ErrClienteRequerido     = fmt.Errorf("cliente/documento requerido")
	ErrRUCInvalido          = fmt.Errorf("RUC invalido")
	ErrStockInsuficiente    = fmt.Errorf("stock insuficiente")
	ErrSerieNoEncontrada    = fmt.Errorf("serie no encontrada")
	ErrLineasVacias         = fmt.Errorf("lineas vacias")
	ErrIdempotencyKeyVacia  = fmt.Errorf("idempotency key vacia")
	ErrProductoNoEncontrado = fmt.Errorf("producto no encontrado")
	ErrProductoInactivo     = fmt.Errorf("producto inactivo")
	// ErrLineaNoCoincideCatalogo: el precio o la afectacion enviados no son los
	// del catalogo (carrito desactualizado o manipulado).
	ErrLineaNoCoincideCatalogo = fmt.Errorf("precio o afectacion no coinciden con el catalogo")
	ErrComprobanteNoEncontrado = fmt.Errorf("comprobante no encontrado")
	ErrOperacionNoPermitida    = fmt.Errorf("operacion no permitida")
	ErrMotivoBajaInvalido      = fmt.Errorf("motivo de baja requerido")
	ErrResumenNoEncontrado     = fmt.Errorf("resumen no encontrado")
	ErrResumenSinBoletas       = fmt.Errorf("no hay boletas informables para la fecha")
	ErrFechaResumenInvalida    = fmt.Errorf("fecha invalida")
	ErrFechaReporteInvalida    = fmt.Errorf("fecha invalida")
	ErrRangoReporteExcedido    = fmt.Errorf("rango de fechas excede 90 dias")
	ErrCDRNoDisponible         = fmt.Errorf("cdr no disponible")
	ErrCDRNoEncontrado         = fmt.Errorf("cdr no encontrado")
	// ErrFacturaNoPermitida: el régimen de la empresa (Nuevo RUS) no permite facturas.
	ErrFacturaNoPermitida = fmt.Errorf("el régimen tributario de la empresa no permite emitir facturas (Nuevo RUS: solo boletas)")
	// ErrNotaCreditoInvalida envuelve los motivos por los que no se puede emitir una nota de crédito.
	ErrNotaCreditoInvalida = fmt.Errorf("nota de credito invalida")
)
