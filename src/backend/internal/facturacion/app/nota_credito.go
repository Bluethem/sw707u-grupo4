package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/google/uuid"
)

// Series fijas de las notas de crédito: la primera letra debe coincidir con
// la del comprobante que modifican (F para facturas, B para boletas).
const (
	SerieNCFactura = "FC01"
	SerieNCBoleta  = "BC01"
)

// NotaCreditoComando pide acreditar un comprobante aceptado.
type NotaCreditoComando struct {
	EmpresaID      string
	ComprobanteID  string
	Motivo         string // catálogo 09
	Sustento       string
	IdempotencyKey string
	// Lineas solo para "devolución por ítem" (07): qué líneas y cuánto.
	Lineas []NotaCreditoLinea
}

type NotaCreditoLinea struct {
	LineaID  int64
	Cantidad int64
}

func errNC(format string, args ...any) error {
	return fmt.Errorf("%w: %s", domain.ErrNotaCreditoInvalida, fmt.Sprintf(format, args...))
}

// EmitirNotaCredito emite una nota de crédito electrónica (tipo 07) que
// referencia una factura o boleta aceptada. Las líneas copian precio y
// afectación del original; la cantidad acreditada por línea nunca supera lo
// vendido menos lo ya acreditado. El stock se repone cuando SUNAT la acepta.
func (e *Emisor) EmitirNotaCredito(ctx context.Context, cmd NotaCreditoComando) (c *domain.Comprobante, created bool, err error) {
	if cmd.IdempotencyKey == "" {
		return nil, false, domain.ErrIdempotencyKeyVacia
	}
	if !domain.MotivoNCSoportado(cmd.Motivo) {
		return nil, false, errNC("motivo %q no soportado", cmd.Motivo)
	}
	if e.Notas == nil {
		return nil, false, fmt.Errorf("notas de credito no configuradas")
	}
	sustento := strings.TrimSpace(cmd.Sustento)
	if sustento == "" {
		return nil, false, errNC("indique el sustento (por qué se emite la nota)")
	}
	if r := []rune(sustento); len(r) > 250 {
		sustento = string(r[:250])
	}

	var comprobante *domain.Comprobante
	err = e.UoW.WithinTransaction(ctx, func(ctx context.Context, tx ports.Tx) error {
		existente, err := e.Comps.GetByIdempotencyKey(ctx, tx, cmd.EmpresaID, cmd.IdempotencyKey)
		if err != nil {
			return err
		}
		if existente != nil {
			comprobante = existente
			return nil
		}
		origen, err := e.Notas.OrigenNotaCredito(ctx, tx, cmd.EmpresaID, cmd.ComprobanteID)
		if err != nil {
			return err
		}
		if origen == nil || origen.Comprobante == nil {
			return domain.ErrComprobanteNoEncontrado
		}
		orig := origen.Comprobante
		if orig.Tipo != domain.TipoFactura && orig.Tipo != domain.TipoBoleta {
			return errNC("solo se acreditan facturas y boletas")
		}
		if orig.Estado != domain.EstadoAceptado && orig.Estado != domain.EstadoObservado {
			return errNC("%s-%d está %s; solo se acreditan comprobantes aceptados por SUNAT", orig.Serie, orig.Numero, orig.Estado)
		}

		lineas, err := lineasNotaCredito(orig, origen.Acreditado, cmd)
		if err != nil {
			return err
		}
		totales := domain.TotalesLinea{}
		for _, l := range lineas {
			totales.ValorVenta = totales.ValorVenta.Add(l.ValorVenta)
			totales.IGV = totales.IGV.Add(l.IGV)
			totales.Total = totales.Total.Add(l.Total)
		}

		serie := SerieNCBoleta
		if orig.Tipo == domain.TipoFactura {
			serie = SerieNCFactura
		}
		numero, err := e.Series.SiguienteNumero(ctx, tx, cmd.EmpresaID, domain.TipoNotaCredito, serie)
		if err != nil {
			return err
		}
		newID := e.NewID
		if newID == nil {
			newID = func() string { return uuid.NewString() }
		}
		comprobante = &domain.Comprobante{
			ID:             newID(),
			EmpresaID:      cmd.EmpresaID,
			Tipo:           domain.TipoNotaCredito,
			Serie:          serie,
			Numero:         numero,
			Estado:         domain.EstadoPendiente,
			Cliente:        orig.Cliente,
			Lineas:         lineas,
			ValorVenta:     totales.ValorVenta.Round(2),
			IGV:            totales.IGV.Round(2),
			Total:          totales.Total.Round(2),
			IdempotencyKey: cmd.IdempotencyKey,
			CreadoEn:       time.Now().UTC(),
			Referencia: &domain.ReferenciaNota{
				ComprobanteID: orig.ID, Tipo: orig.Tipo, Serie: orig.Serie, Numero: orig.Numero,
				Motivo: cmd.Motivo, Sustento: sustento,
			},
		}
		if err := e.Comps.Insert(ctx, tx, comprobante); err != nil {
			return err
		}
		if err := e.Outbox.EnqueueEnvio(ctx, tx, comprobante.ID); err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	if created {
		e.generarRepresentaciones(ctx, comprobante)
	}
	return comprobante, created, nil
}

// lineasNotaCredito arma las líneas de la nota: todas las pendientes para
// motivos totales (01, 06) o las pedidas para la devolución por ítem (07).
func lineasNotaCredito(orig *domain.Comprobante, acreditado map[int64]int64, cmd NotaCreditoComando) ([]domain.LineaComprobante, error) {
	pedidas := map[int64]int64{}
	if domain.MotivoNCTotal(cmd.Motivo) {
		for _, l := range orig.Lineas {
			if acreditado[l.ID] > 0 {
				return nil, errNC("%s-%d ya tiene notas de crédito; use devolución por ítem para lo que falta", orig.Serie, orig.Numero)
			}
			pedidas[l.ID] = l.Cantidad
		}
	} else {
		if len(cmd.Lineas) == 0 {
			return nil, errNC("indique qué productos y cuántos se devuelven")
		}
		for _, p := range cmd.Lineas {
			if p.Cantidad <= 0 {
				continue
			}
			pedidas[p.LineaID] += p.Cantidad
		}
		if len(pedidas) == 0 {
			return nil, errNC("las cantidades a devolver deben ser mayores que cero")
		}
	}

	lineas := make([]domain.LineaComprobante, 0, len(pedidas))
	usadas := 0
	for _, l := range orig.Lineas {
		cantidad, ok := pedidas[l.ID]
		if !ok {
			continue
		}
		usadas++
		disponible := l.Cantidad - acreditado[l.ID]
		if cantidad > disponible {
			return nil, errNC("%s: se puede acreditar como máximo %d (vendido %d, ya acreditado %d)",
				descripcionCorta(l), disponible, l.Cantidad, acreditado[l.ID])
		}
		total, err := domain.CalcularLinea(domain.LineaCalculo{
			Cantidad: cantidad, PrecioUnitario: l.PrecioUnit, Afectacion: l.Afectacion,
		})
		if err != nil {
			return nil, err
		}
		lineas = append(lineas, domain.LineaComprobante{
			RefLineaID: l.ID, ProductoID: l.ProductoID, Codigo: l.Codigo,
			Descripcion: l.Descripcion, Unidad: l.Unidad, Cantidad: cantidad,
			PrecioUnit: l.PrecioUnit, Afectacion: l.Afectacion,
			ValorVenta: total.ValorVenta, IGV: total.IGV, Total: total.Total,
		})
	}
	if usadas != len(pedidas) {
		return nil, errNC("una de las líneas indicadas no pertenece a %s-%d", orig.Serie, orig.Numero)
	}
	return lineas, nil
}

func descripcionCorta(l domain.LineaComprobante) string {
	if d := strings.TrimSpace(l.Descripcion); d != "" {
		return d
	}
	return l.Codigo
}
