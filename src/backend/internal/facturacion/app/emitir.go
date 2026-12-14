package app

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/pdf"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/ubl"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type EmitirComando struct {
	EmpresaID      string
	Tipo           domain.TipoComprobante
	Serie          string
	Cliente        *domain.DatosCliente
	Lineas         []EmitirLinea
	IdempotencyKey string
}

type EmitirLinea struct {
	ProductoID     string
	Cantidad       int64
	PrecioUnitario decimal.Decimal
	Afectacion     domain.Afectacion
}

// EmitirLibreComando emite una venta sin producto de catálogo ni control de
// stock. Está pensado para integraciones (ecommerce, cursos, servicios): la
// descripción, unidad y precio vienen del payload.
type EmitirLibreComando struct {
	EmpresaID      string
	Tipo           domain.TipoComprobante
	Serie          string
	Cliente        *domain.DatosCliente
	Lineas         []EmitirLineaLibre
	IdempotencyKey string
}

type EmitirLineaLibre struct {
	Descripcion    string
	Unidad         string
	Cantidad       int64
	PrecioUnitario decimal.Decimal
	Afectacion     domain.Afectacion
}

type EmpresaReader interface {
	Obtener(ctx context.Context, empresaID string) (ruc, razon string, err error)
}

type Emisor struct {
	UoW       ports.UnitOfWork
	Stock     ports.StockPort
	Productos ProductoConsulta
	Series    ports.SeriesRepository
	Comps     ports.ComprobanteRepository
	Outbox    ports.OutboxPublisher
	Firma     ports.FirmaPort
	FirmaFor  ports.FirmaResolver
	PDF       ports.PdfPort
	Storage   ports.StoragePort
	Empresas  EmpresaReader
	// Notas lee el comprobante a acreditar al emitir una nota de crédito.
	Notas ports.NotaCreditoRepository
	// Regimen (opcional) dice si el régimen de la empresa permite facturas.
	Regimen RegimenPolicy
	NewID   func() string
}

// RegimenPolicy consulta las reglas del régimen tributario de la empresa.
type RegimenPolicy interface {
	PermiteFactura(ctx context.Context, empresaID string) (bool, error)
}

type emitirDatos struct {
	EmpresaID      string
	Tipo           domain.TipoComprobante
	Serie          string
	Cliente        *domain.DatosCliente
	Lineas         []domain.LineaComprobante
	Total          decimal.Decimal
	Stock          []ports.StockLinea
	IdempotencyKey string
}

func (e *Emisor) Emitir(ctx context.Context, cmd EmitirComando) (c *domain.Comprobante, created bool, err error) {
	if cmd.IdempotencyKey == "" {
		return nil, false, domain.ErrIdempotencyKeyVacia
	}
	if len(cmd.Lineas) == 0 {
		return nil, false, domain.ErrLineasVacias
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

		if e.Productos == nil {
			return fmt.Errorf("producto consulta no configurado")
		}
		// El catálogo manda: precio y afectación (que define el IGV) no pueden
		// venir del navegador sin control.
		productos := make([]ports.ProductoEmision, len(cmd.Lineas))
		for i, linea := range cmd.Lineas {
			producto, err := e.Productos.ObtenerParaEmision(ctx, cmd.EmpresaID, linea.ProductoID)
			if err != nil {
				return err
			}
			if !producto.Activo {
				return domain.ErrProductoInactivo
			}
			if !linea.PrecioUnitario.Equal(producto.Precio) || linea.Afectacion != producto.Afectacion {
				return fmt.Errorf("%w: producto %s (catalogo %s %s)",
					domain.ErrLineaNoCoincideCatalogo, producto.Codigo, producto.Precio.StringFixed(2), producto.Afectacion)
			}
			productos[i] = producto
		}

		lineas, totales, err := calcularLineas(cmd.Lineas)
		if err != nil {
			return err
		}

		var stock []ports.StockLinea
		for i, producto := range productos {
			// Copia del producto en la línea: lo que se imprime y se envía a SUNAT.
			lineas[i].Codigo = producto.Codigo
			lineas[i].Descripcion = producto.Descripcion
			lineas[i].Unidad = producto.Unidad
			if producto.ControlaStock {
				stock = append(stock, ports.StockLinea{ProductoID: cmd.Lineas[i].ProductoID, Cantidad: cmd.Lineas[i].Cantidad})
			}
		}

		creado, err := e.persistir(ctx, tx, emitirDatos{
			EmpresaID: cmd.EmpresaID, Tipo: cmd.Tipo, Serie: cmd.Serie,
			Cliente: cmd.Cliente, Lineas: lineas, Total: totales.Total, Stock: stock,
			IdempotencyKey: cmd.IdempotencyKey,
		})
		if err != nil {
			return err
		}
		comprobante = creado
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

// EmitirLibre registra una venta con líneas libres: sin producto, sin stock y
// con la descripción/unidad que envía la integración.
func (e *Emisor) EmitirLibre(ctx context.Context, cmd EmitirLibreComando) (c *domain.Comprobante, created bool, err error) {
	if cmd.IdempotencyKey == "" {
		return nil, false, domain.ErrIdempotencyKeyVacia
	}
	if len(cmd.Lineas) == 0 {
		return nil, false, domain.ErrLineasVacias
	}

	lineas, totales, err := calcularLineasLibres(cmd.Lineas)
	if err != nil {
		return nil, false, err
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
		creado, err := e.persistir(ctx, tx, emitirDatos{
			EmpresaID: cmd.EmpresaID, Tipo: cmd.Tipo, Serie: cmd.Serie,
			Cliente: cmd.Cliente, Lineas: lineas, Total: totales.Total,
			IdempotencyKey: cmd.IdempotencyKey,
		})
		if err != nil {
			return err
		}
		comprobante = creado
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

// persistir valida la identificación, descuenta stock si aplica, toma el
// correlativo e inserta comprobante + outbox. Compartido por Emitir y
// EmitirLibre para que ambos caminos tengan las mismas reglas.
func (e *Emisor) persistir(ctx context.Context, tx ports.Tx, datos emitirDatos) (*domain.Comprobante, error) {
	if err := domain.ValidarIdentificacion(datos.Tipo, datos.Total, datos.Cliente); err != nil {
		return nil, err
	}
	if datos.Tipo == domain.TipoFactura && e.Regimen != nil {
		permite, err := e.Regimen.PermiteFactura(ctx, datos.EmpresaID)
		if err != nil {
			return nil, err
		}
		if !permite {
			return nil, domain.ErrFacturaNoPermitida
		}
	}
	numero, err := e.Series.SiguienteNumero(ctx, tx, datos.EmpresaID, datos.Tipo, datos.Serie)
	if err != nil {
		return nil, err
	}

	// Los totales llegan ya calculados por línea; se suman para que Insert y
	// SUNAT usen exactamente la misma cabecera.
	totales := domain.TotalesLinea{}
	for _, linea := range datos.Lineas {
		totales.ValorVenta = totales.ValorVenta.Add(linea.ValorVenta)
		totales.IGV = totales.IGV.Add(linea.IGV)
		totales.Total = totales.Total.Add(linea.Total)
	}

	newID := e.NewID
	if newID == nil {
		newID = func() string { return uuid.NewString() }
	}
	comprobante := &domain.Comprobante{
		ID:             newID(),
		EmpresaID:      datos.EmpresaID,
		Tipo:           datos.Tipo,
		Serie:          datos.Serie,
		Numero:         numero,
		Estado:         domain.EstadoPendiente,
		Cliente:        datos.Cliente,
		Lineas:         datos.Lineas,
		ValorVenta:     totales.ValorVenta.Round(2),
		IGV:            totales.IGV.Round(2),
		Total:          totales.Total.Round(2),
		IdempotencyKey: datos.IdempotencyKey,
		CreadoEn:       time.Now().UTC(),
	}

	if err := e.Comps.Insert(ctx, tx, comprobante); err != nil {
		return nil, err
	}
	// El stock se descuenta después de insertar el comprobante para que el
	// movimiento "venta" quede ligado a él; si no alcanza, la transacción
	// entera se revierte (también el correlativo).
	if len(datos.Stock) > 0 {
		if err := e.Stock.Descontar(ctx, tx, datos.EmpresaID, comprobante.ID, datos.Stock); err != nil {
			return nil, err
		}
	}
	if err := e.Outbox.EnqueueEnvio(ctx, tx, comprobante.ID); err != nil {
		return nil, err
	}
	return comprobante, nil
}

func calcularLineas(lineas []EmitirLinea) ([]domain.LineaComprobante, domain.TotalesLinea, error) {
	resultado := make([]domain.LineaComprobante, 0, len(lineas))
	calculos := make([]domain.TotalesLinea, 0, len(lineas))
	for _, linea := range lineas {
		total, err := domain.CalcularLinea(domain.LineaCalculo{
			Cantidad:       linea.Cantidad,
			PrecioUnitario: linea.PrecioUnitario,
			Afectacion:     linea.Afectacion,
		})
		if err != nil {
			return nil, domain.TotalesLinea{}, err
		}
		resultado = append(resultado, domain.LineaComprobante{
			ProductoID: linea.ProductoID,
			Cantidad:   linea.Cantidad,
			PrecioUnit: linea.PrecioUnitario,
			Afectacion: linea.Afectacion,
			ValorVenta: total.ValorVenta,
			IGV:        total.IGV,
			Total:      total.Total,
		})
		calculos = append(calculos, total)
	}
	return resultado, domain.SumarTotales(calculos), nil
}

func calcularLineasLibres(lineas []EmitirLineaLibre) ([]domain.LineaComprobante, domain.TotalesLinea, error) {
	resultado := make([]domain.LineaComprobante, 0, len(lineas))
	calculos := make([]domain.TotalesLinea, 0, len(lineas))
	for _, linea := range lineas {
		descripcion := strings.TrimSpace(linea.Descripcion)
		if descripcion == "" {
			return nil, domain.TotalesLinea{}, fmt.Errorf("descripcion requerida en linea libre")
		}
		unidad := strings.ToUpper(strings.TrimSpace(linea.Unidad))
		if unidad == "" {
			unidad = "NIU"
		}
		total, err := domain.CalcularLinea(domain.LineaCalculo{
			Cantidad:       linea.Cantidad,
			PrecioUnitario: linea.PrecioUnitario,
			Afectacion:     linea.Afectacion,
		})
		if err != nil {
			return nil, domain.TotalesLinea{}, err
		}
		resultado = append(resultado, domain.LineaComprobante{
			Descripcion: descripcion,
			Unidad:      unidad,
			Cantidad:    linea.Cantidad,
			PrecioUnit:  linea.PrecioUnitario,
			Afectacion:  linea.Afectacion,
			ValorVenta:  total.ValorVenta,
			IGV:         total.IGV,
			Total:       total.Total,
		})
		calculos = append(calculos, total)
	}
	return resultado, domain.SumarTotales(calculos), nil
}

// generarRepresentaciones genera, firma y guarda el XML y el PDF después del
// commit. No revierte la venta si falla (la emisión ya es válida localmente),
// pero registra la causa: el worker intentará regenerar el XML y, si no puede,
// marcará el envío como fallido con ese mismo motivo.
func (e *Emisor) generarRepresentaciones(ctx context.Context, c *domain.Comprobante) {
	ref := fmt.Sprintf("%s %s-%d (%s)", c.Tipo, c.Serie, c.Numero, c.ID)
	emisorRUC, emisorRazon := "", ""
	if e.Empresas != nil {
		ruc, razon, err := e.Empresas.Obtener(ctx, c.EmpresaID)
		if err != nil {
			log.Printf("emision: %s: no se pudo leer el emisor: %v", ref, err)
		} else {
			emisorRUC, emisorRazon = ruc, razon
		}
	}
	if e.Firma != nil || e.FirmaFor != nil {
		if err := e.guardarXML(ctx, c, emisorRUC, emisorRazon); err != nil {
			log.Printf("emision: %s: xml no generado: %v", ref, err)
		}
	}
	if e.PDF != nil {
		pdfCtx := pdf.WithEmisor(ctx, emisorRUC, emisorRazon)
		data, err := e.PDF.Generar(pdfCtx, c)
		if err == nil && e.Storage != nil {
			err = e.Storage.Guardar(ctx, c.ID+".pdf", data)
		}
		if err != nil {
			log.Printf("emision: %s: pdf no generado: %v", ref, err)
		}
	}
}

func (e *Emisor) firma(ctx context.Context, empresaID string) (ports.FirmaPort, error) {
	if e.FirmaFor != nil {
		return e.FirmaFor.FirmaFor(ctx, empresaID)
	}
	return e.Firma, nil
}

func (e *Emisor) guardarXML(ctx context.Context, c *domain.Comprobante, emisorRUC, emisorRazon string) error {
	if e.Storage == nil {
		return fmt.Errorf("storage no configurado")
	}
	firmador, err := e.firma(ctx, c.EmpresaID)
	if err != nil {
		return err
	}
	if firmador == nil {
		return fmt.Errorf("firma no configurada")
	}
	xml, err := ubl.Generar(c, emisorRUC, emisorRazon)
	if err != nil {
		return err
	}
	firmado, err := firmador.FirmarXML(ctx, xml)
	if err != nil {
		return fmt.Errorf("firma: %w", err)
	}
	return e.Storage.Guardar(ctx, c.ID+".xml", firmado)
}
