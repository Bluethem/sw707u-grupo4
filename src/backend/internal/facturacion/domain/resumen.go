package domain

import "time"

type EstadoResumen string

const (
	ResumenPendiente EstadoResumen = "PENDIENTE"
	ResumenEnviado   EstadoResumen = "ENVIADO"
	ResumenAceptado  EstadoResumen = "ACEPTADO"
	ResumenRechazado EstadoResumen = "RECHAZADO"
)

type ResumenDiario struct {
	ID          string
	EmpresaID   string
	Fecha       time.Time
	Correlativo int
	Estado      EstadoResumen
	Ticket      string
	// Generado es el día (hora de Perú) en que se armó el resumen; va en su
	// identificador RC-AAAAMMDD-n.
	Generado     time.Time
	SunatCodigo  string
	SunatMensaje string
	CreadoEn     time.Time
	Comprobantes []ResumenComprobanteItem
}

// ComunicacionBaja es una comunicación de baja (RA) de una factura aceptada.
type ComunicacionBaja struct {
	ID            string
	EmpresaID     string
	ComprobanteID string
	Generado      time.Time
	Correlativo   int
	Estado        EstadoResumen
	Ticket        string
	SunatCodigo   string
	SunatMensaje  string
}

type ResumenComprobanteItem struct {
	ComprobanteID string
	Anulado       bool
	Tipo          TipoComprobante
	Serie         string
	Numero        int64
	Estado        EstadoComprobante
}
