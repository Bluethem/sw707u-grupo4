package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

type EstadoComprobante string

const (
	EstadoPendiente     EstadoComprobante = "PENDIENTE"
	EstadoEnviado       EstadoComprobante = "ENVIADO"
	EstadoAceptado      EstadoComprobante = "ACEPTADO"
	EstadoObservado     EstadoComprobante = "OBSERVADO"
	EstadoRechazado     EstadoComprobante = "RECHAZADO"
	EstadoAnulada       EstadoComprobante = "ANULADA"
	EstadoPendienteBaja EstadoComprobante = "PENDIENTE_BAJA"
)

type Comprobante struct {
	ID             string
	EmpresaID      string
	Tipo           TipoComprobante
	Serie          string
	Numero         int64
	Estado         EstadoComprobante
	Cliente        *DatosCliente
	Lineas         []LineaComprobante
	ValorVenta     decimal.Decimal
	IGV            decimal.Decimal
	Total          decimal.Decimal
	IdempotencyKey string
	BajaMotivo     string
	CreadoEn       time.Time
	// Referencia solo existe en notas de crédito: el comprobante que acreditan.
	Referencia *ReferenciaNota
	// SunatCodigo y SunatMensaje guardan la última respuesta de SUNAT.
	SunatCodigo  string
	SunatMensaje string
}

// ReferenciaNota identifica el comprobante modificado por una nota de crédito
// y el motivo (catálogo 09) con su sustento.
type ReferenciaNota struct {
	ComprobanteID string
	Tipo          TipoComprobante
	Serie         string
	Numero        int64
	Motivo        string
	Sustento      string
}

// Motivos de nota de crédito (catálogo 09) que el sistema sabe emitir.
const (
	MotivoNCAnulacion         = "01"
	MotivoNCDevolucionTotal   = "06"
	MotivoNCDevolucionPorItem = "07"
)

// MotivoNCSoportado indica si el sistema sabe emitir el motivo.
func MotivoNCSoportado(m string) bool {
	switch m {
	case MotivoNCAnulacion, MotivoNCDevolucionTotal, MotivoNCDevolucionPorItem:
		return true
	}
	return false
}

// MotivoNCTotal: el motivo acredita el comprobante completo (todas las líneas
// y cantidades); solo "devolución por ítem" admite acreditar una parte.
func MotivoNCTotal(m string) bool {
	return m == MotivoNCAnulacion || m == MotivoNCDevolucionTotal
}

// MotivoNCReponeStock: la mercadería vuelve al almacén al aceptarse la nota.
func MotivoNCReponeStock(m string) bool {
	return MotivoNCSoportado(m)
}

type LineaComprobante struct {
	// ID es el id de la línea en la base de datos (0 antes de guardarla).
	ID int64
	// RefLineaID: en una nota de crédito, la línea del comprobante original.
	RefLineaID int64
	ProductoID string
	// Codigo, Descripcion y Unidad son una copia del producto al momento de
	// emitir: el comprobante no debe cambiar si luego se edita el catálogo.
	Codigo      string
	Descripcion string
	Unidad      string
	Cantidad    int64
	PrecioUnit  decimal.Decimal
	Afectacion  Afectacion
	ValorVenta  decimal.Decimal
	IGV         decimal.Decimal
	Total       decimal.Decimal
}
