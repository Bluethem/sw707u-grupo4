package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/ubl"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
)

const defaultClaimBatch = 10

type ProcesadorEnvio struct {
	Outbox       ports.OutboxConsumer
	Comprobantes ports.ComprobanteEnvioStore
	Resumenes    ports.ResumenStore
	// Bajas guarda las comunicaciones de baja (RA) de facturas.
	Bajas    ports.BajaStore
	Storage  ports.StoragePort
	Sunat    ports.SunatGateway
	SunatFor ports.SunatGatewayResolver
	// Documentos (opcional) regenera y firma el XML desde la base de datos
	// cuando no está en el storage. Sin él, un XML faltante falla el trabajo.
	Documentos  *Documentos
	Webhooks    ports.WebhookPublisher
	// Stock (opcional) repone lo vendido cuando SUNAT acepta una anulación o
	// una nota de crédito.
	Stock       ports.StockReposicion
	BatchSize   int
	MaxIntentos int
	BackoffBase time.Duration
	// EsperaTicket es cuánto esperar entre consultas getStatus de un ticket
	// de resumen o baja (por defecto 10 s).
	EsperaTicket time.Duration
	Now          func() time.Time
}

func CalcularBackoff(intentos int, base time.Duration) time.Duration {
	if base <= 0 {
		base = time.Second
	}
	if intentos < 0 {
		intentos = 0
	}
	exp := 1 << intentos
	if exp > 60 {
		exp = 60
	}
	return time.Duration(exp) * base
}

func (p *ProcesadorEnvio) RunOnce(ctx context.Context) error {
	limit := p.BatchSize
	if limit <= 0 {
		limit = defaultClaimBatch
	}
	jobs, err := p.Outbox.Claim(ctx, limit)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if err := p.procesarJob(ctx, job); err != nil {
			return err
		}
	}
	return nil
}

func (p *ProcesadorEnvio) procesarJob(ctx context.Context, job ports.OutboxJob) error {
	switch job.TipoTrabajo {
	case ports.TipoTrabajoEnvioComprobante:
		return p.procesarEnvioComprobante(ctx, job)
	case ports.TipoTrabajoBajaFactura:
		return p.procesarBajaFactura(ctx, job)
	case ports.TipoTrabajoResumenDiario:
		return p.procesarResumenDiario(ctx, job)
	default:
		return p.Outbox.Fail(ctx, job.ID, fmt.Sprintf("tipo_trabajo desconocido: %q", job.TipoTrabajo))
	}
}

func (p *ProcesadorEnvio) procesarEnvioComprobante(ctx context.Context, job ports.OutboxJob) error {
	c, err := p.Comprobantes.GetByComprobanteID(ctx, job.ComprobanteID)
	if err != nil {
		return err
	}
	if c == nil {
		return p.Outbox.Fail(ctx, job.ID, "comprobante no encontrado")
	}

	xml, err := p.obtenerXML(ctx, c)
	if err != nil {
		// Sin XML firmado no se llama a SUNAT. Es un problema de datos o de
		// configuración (emisor, certificado, storage) que un reintento no
		// arregla: el trabajo queda fallido con la causa y el comprobante en
		// PENDIENTE para que un admin lo reenvíe tras corregirlo.
		msg := fmt.Sprintf("comprobante %s-%d: %v", c.Serie, c.Numero, err)
		log.Printf("worker: envio %s: %s", c.ID, msg)
		return p.Outbox.Fail(ctx, job.ID, msg)
	}

	if err := p.Comprobantes.UpdateEstado(ctx, c.ID, domain.EstadoEnviado); err != nil {
		return err
	}

	gw, err := p.gateway(ctx, c.EmpresaID)
	if err != nil {
		return p.Outbox.Fail(ctx, job.ID, err.Error())
	}
	res, err := gw.Enviar(ctx, c.ID, xml)
	if err != nil {
		_ = p.Comprobantes.UpdateEstado(ctx, c.ID, domain.EstadoPendiente)
		if errors.Is(err, ports.ErrGatewayOcupado) {
			return p.reprogramar(ctx, job, err)
		}
		return p.reintentarOFallar(ctx, job, err.Error())
	}

	p.guardarRespuesta(ctx, c.ID, res.Codigo, res.Mensaje)
	if res.Aceptado {
		if len(res.CDR) > 0 && p.Storage != nil {
			_ = p.Storage.Guardar(ctx, c.ID+".cdr", res.CDR)
		}
		if err := p.Comprobantes.UpdateEstado(ctx, c.ID, domain.EstadoAceptado); err != nil {
			return err
		}
		if c.Tipo == domain.TipoNotaCredito && c.Referencia != nil && domain.MotivoNCReponeStock(c.Referencia.Motivo) {
			p.reponerStock(ctx, c.ID, fmt.Sprintf("Nota de crédito %s-%d", c.Serie, c.Numero))
		}
		p.emitirWebhook(ctx, c.EmpresaID, c.ID, ports.WebhookComprobanteAceptado)
		return p.Outbox.Complete(ctx, job.ID)
	}

	if err := p.Comprobantes.UpdateEstado(ctx, c.ID, domain.EstadoRechazado); err != nil {
		return err
	}
	p.emitirWebhook(ctx, c.EmpresaID, c.ID, ports.WebhookComprobanteRechazado)
	return p.Outbox.Complete(ctx, job.ID)
}

// procesarResumenDiario envía el resumen diario de boletas (RC) y luego
// consulta su ticket. El mismo trabajo vuelve a la cola entre consultas sin
// gastar intentos: SUNAT procesa los resúmenes de forma asíncrona.
func (p *ProcesadorEnvio) procesarResumenDiario(ctx context.Context, job ports.OutboxJob) error {
	if p.Resumenes == nil {
		return p.Outbox.Fail(ctx, job.ID, "resumen store no configurado")
	}
	resumenID := job.ReferenciaID
	if resumenID == "" {
		return p.Outbox.Fail(ctx, job.ID, "referencia_id resumen vacio")
	}
	r, items, err := p.Resumenes.GetWorkerData(ctx, resumenID)
	if err != nil {
		return p.Outbox.Fail(ctx, job.ID, err.Error())
	}
	if r.Estado == domain.ResumenAceptado || r.Estado == domain.ResumenRechazado {
		return p.Outbox.Complete(ctx, job.ID)
	}
	gw, err := p.gateway(ctx, r.EmpresaID)
	if err != nil {
		return p.Outbox.Fail(ctx, job.ID, err.Error())
	}

	if r.Ticket == "" {
		xml, err := p.xmlResumen(ctx, r, items)
		if err != nil {
			return p.Outbox.Fail(ctx, job.ID, fmt.Sprintf("resumen %s: %v", resumenID, err))
		}
		ticket, err := gw.EnviarResumen(ctx, xml)
		if err != nil {
			return p.errorEnvioTicket(ctx, job, err, func(codigo, mensaje string) error {
				if err := p.Resumenes.UpdateEstado(ctx, resumenID, domain.ResumenRechazado, ""); err != nil {
					return err
				}
				return p.Resumenes.GuardarRespuesta(ctx, resumenID, codigo, mensaje)
			})
		}
		if p.Storage != nil {
			_ = p.Storage.Guardar(ctx, "resumen-"+resumenID+".xml", xml)
		}
		if err := p.Resumenes.UpdateEstado(ctx, resumenID, domain.ResumenEnviado, ticket); err != nil {
			return err
		}
		return p.esperarTicket(ctx, job, "ticket "+ticket+" en proceso")
	}

	res, err := gw.ConsultarTicket(ctx, r.Ticket)
	if err != nil {
		return p.reintentarOFallar(ctx, job, err.Error())
	}
	switch res.Estado {
	case ports.TicketEnProceso:
		return p.esperarTicket(ctx, job, "ticket "+r.Ticket+" en proceso")
	case ports.TicketAceptado:
		if len(res.CDR) > 0 && p.Storage != nil {
			_ = p.Storage.Guardar(ctx, "resumen-"+resumenID+".cdr", res.CDR)
		}
		if err := p.Resumenes.UpdateEstado(ctx, resumenID, domain.ResumenAceptado, r.Ticket); err != nil {
			return err
		}
		if err := p.Resumenes.GuardarRespuesta(ctx, resumenID, res.Codigo, res.Mensaje); err != nil {
			return err
		}
		for _, item := range items {
			nuevo, evento := domain.EstadoAceptado, ports.WebhookComprobanteAceptado
			if item.Anulado {
				nuevo, evento = domain.EstadoAnulada, ports.WebhookComprobanteAnulado
			}
			if err := p.Comprobantes.UpdateEstado(ctx, item.ComprobanteID, nuevo); err != nil {
				return err
			}
			if item.Anulado {
				p.reponerStock(ctx, item.ComprobanteID, "Anulación de boleta (resumen "+ubl.IDResumen("RC", r.Generado, r.Correlativo)+")")
			}
			p.emitirWebhook(ctx, r.EmpresaID, item.ComprobanteID, evento)
		}
		return p.Outbox.Complete(ctx, job.ID)
	default:
		if err := p.Resumenes.UpdateEstado(ctx, resumenID, domain.ResumenRechazado, r.Ticket); err != nil {
			return err
		}
		if err := p.Resumenes.GuardarRespuesta(ctx, resumenID, res.Codigo, res.Mensaje); err != nil {
			return err
		}
		return p.Outbox.CompleteWithError(ctx, job.ID, fmt.Sprintf("%s: %s", res.Codigo, res.Mensaje))
	}
}

func (p *ProcesadorEnvio) xmlResumen(ctx context.Context, r *domain.ResumenDiario, items []ports.ResumenWorkerItem) ([]byte, error) {
	if p.Documentos == nil {
		return nil, fmt.Errorf("documentos no configurado (firma del resumen)")
	}
	lineas := make([]ubl.LineaResumen, 0, len(items))
	for _, item := range items {
		c, err := p.Comprobantes.GetByComprobanteID(ctx, item.ComprobanteID)
		if err != nil {
			return nil, err
		}
		if c == nil {
			return nil, fmt.Errorf("boleta %s no encontrada", item.ComprobanteID)
		}
		lineas = append(lineas, ubl.LineaResumen{Comprobante: c, Anular: item.Anulado})
	}
	id := ubl.IDResumen("RC", r.Generado, r.Correlativo)
	return p.Documentos.FirmarConEmisor(ctx, r.EmpresaID, func(ruc, razon string) ([]byte, error) {
		return ubl.GenerarResumen(id, r.Fecha, r.Generado, ruc, razon, lineas)
	})
}

// procesarBajaFactura envía la comunicación de baja (RA) de una factura
// aceptada y consulta su ticket hasta que SUNAT la acepte o rechace.
func (p *ProcesadorEnvio) procesarBajaFactura(ctx context.Context, job ports.OutboxJob) error {
	c, err := p.Comprobantes.GetByComprobanteID(ctx, job.ComprobanteID)
	if err != nil {
		return err
	}
	if c == nil {
		return p.Outbox.Fail(ctx, job.ID, "comprobante no encontrado")
	}
	if c.Estado != domain.EstadoPendienteBaja {
		// Ya resuelta (o revertida) por un procesamiento anterior.
		return p.Outbox.Complete(ctx, job.ID)
	}
	if p.Bajas == nil || p.Documentos == nil {
		return p.Outbox.Fail(ctx, job.ID, "bajas no configuradas en el worker")
	}
	gw, err := p.gateway(ctx, c.EmpresaID)
	if err != nil {
		return p.Outbox.Fail(ctx, job.ID, err.Error())
	}
	b, err := p.Bajas.Vigente(ctx, c.EmpresaID, c.ID, ubl.FechaPeru(p.now()))
	if err != nil {
		return p.reintentarOFallar(ctx, job, err.Error())
	}

	rechazar := func(codigo, mensaje string) error {
		b.Estado, b.SunatCodigo, b.SunatMensaje = domain.ResumenRechazado, codigo, mensaje
		if err := p.Bajas.Actualizar(ctx, b); err != nil {
			return err
		}
		// La factura sigue vigente en SUNAT: vuelve a ACEPTADO.
		return p.Comprobantes.UpdateEstado(ctx, c.ID, domain.EstadoAceptado)
	}

	if b.Ticket == "" {
		id := ubl.IDResumen("RA", b.Generado, b.Correlativo)
		xml, err := p.Documentos.FirmarConEmisor(ctx, c.EmpresaID, func(ruc, razon string) ([]byte, error) {
			return ubl.GenerarBaja(id, ubl.FechaPeru(c.CreadoEn), b.Generado, ruc, razon,
				[]ubl.LineaBaja{{Serie: c.Serie, Numero: c.Numero, Motivo: c.BajaMotivo}})
		})
		if err != nil {
			return p.Outbox.Fail(ctx, job.ID, fmt.Sprintf("baja %s-%d: %v", c.Serie, c.Numero, err))
		}
		ticket, err := gw.EnviarResumen(ctx, xml)
		if err != nil {
			return p.errorEnvioTicket(ctx, job, err, rechazar)
		}
		if p.Storage != nil {
			_ = p.Storage.Guardar(ctx, c.ID+".baja.xml", xml)
		}
		b.Ticket, b.Estado = ticket, domain.ResumenEnviado
		if err := p.Bajas.Actualizar(ctx, b); err != nil {
			return err
		}
		return p.esperarTicket(ctx, job, "ticket "+ticket+" en proceso")
	}

	res, err := gw.ConsultarTicket(ctx, b.Ticket)
	if err != nil {
		return p.reintentarOFallar(ctx, job, err.Error())
	}
	switch res.Estado {
	case ports.TicketEnProceso:
		return p.esperarTicket(ctx, job, "ticket "+b.Ticket+" en proceso")
	case ports.TicketAceptado:
		if len(res.CDR) > 0 && p.Storage != nil {
			_ = p.Storage.Guardar(ctx, c.ID+".baja.cdr", res.CDR)
		}
		b.Estado, b.SunatCodigo, b.SunatMensaje = domain.ResumenAceptado, res.Codigo, res.Mensaje
		if err := p.Bajas.Actualizar(ctx, b); err != nil {
			return err
		}
		if err := p.Comprobantes.UpdateEstado(ctx, c.ID, domain.EstadoAnulada); err != nil {
			return err
		}
		p.reponerStock(ctx, c.ID, fmt.Sprintf("Anulación de %s-%d", c.Serie, c.Numero))
		p.emitirWebhook(ctx, c.EmpresaID, c.ID, ports.WebhookComprobanteAnulado)
		return p.Outbox.Complete(ctx, job.ID)
	default:
		if err := rechazar(res.Codigo, res.Mensaje); err != nil {
			return err
		}
		return p.Outbox.CompleteWithError(ctx, job.ID, fmt.Sprintf("%s: %s", res.Codigo, res.Mensaje))
	}
}

// errorEnvioTicket decide qué hacer cuando sendSummary falla: límite de
// ritmo local -> reprogramar; rechazo de SUNAT -> registrar y cerrar; otro
// error (red, 5xx) -> reintentar con backoff.
func (p *ProcesadorEnvio) errorEnvioTicket(ctx context.Context, job ports.OutboxJob, err error, rechazar func(codigo, mensaje string) error) error {
	if errors.Is(err, ports.ErrGatewayOcupado) {
		return p.reprogramar(ctx, job, err)
	}
	if errors.Is(err, ports.ErrSunatRechazoEnvio) {
		codigo, mensaje := "SOAP_FAULT", err.Error()
		var detalle interface{ Detalle() (string, string) }
		if errors.As(err, &detalle) {
			codigo, mensaje = detalle.Detalle()
		}
		if rerr := rechazar(codigo, mensaje); rerr != nil {
			return rerr
		}
		return p.Outbox.CompleteWithError(ctx, job.ID, err.Error())
	}
	return p.reintentarOFallar(ctx, job, err.Error())
}

// esperarTicket vuelve a encolar el trabajo para consultar el ticket más
// tarde, sin contar un intento (SUNAT no falló, solo no terminó).
func (p *ProcesadorEnvio) esperarTicket(ctx context.Context, job ports.OutboxJob, nota string) error {
	espera := p.EsperaTicket
	if espera <= 0 {
		espera = 10 * time.Second
	}
	return p.Outbox.Retry(ctx, job.ID, job.Intentos, p.now().Add(espera), nota)
}

// ErrXMLNoDisponible indica que no hay XML firmado para enviar a SUNAT.
var ErrXMLNoDisponible = errors.New("xml firmado no disponible")

// obtenerXML lee el XML firmado del storage. Si falta (por ejemplo, porque la
// generación posterior a la emisión falló), intenta regenerarlo con
// Documentos. Nunca devuelve un XML de relleno.
func (p *ProcesadorEnvio) obtenerXML(ctx context.Context, c *domain.Comprobante) ([]byte, error) {
	key := c.ID + ".xml"
	var causa error = errors.New("storage no configurado")
	if p.Storage != nil {
		data, err := p.Storage.Leer(ctx, key)
		if err == nil && len(data) > 0 {
			return data, nil
		}
		if err == nil {
			err = errors.New("archivo vacio")
		}
		causa = err
	}
	if p.Documentos == nil {
		return nil, fmt.Errorf("%w: %v", ErrXMLNoDisponible, causa)
	}
	data, err := p.Documentos.XML(ctx, c.EmpresaID, c.ID)
	if err != nil {
		return nil, fmt.Errorf("%w: no se pudo regenerar: %v", ErrXMLNoDisponible, err)
	}
	log.Printf("worker: xml de %s regenerado (no estaba en storage: %v)", c.ID, causa)
	return data, nil
}

// reprogramar vuelve a encolar el trabajo cuando el gateway pide esperar (límite
// de ritmo local). No cuenta como intento: SUNAT no falló. Antes se contaba y,
// con varios trabajos en el mismo lote, todos agotaban sus intentos en segundos
// y quedaban fallidos sin haber llegado a SUNAT.
func (p *ProcesadorEnvio) reprogramar(ctx context.Context, job ports.OutboxJob, err error) error {
	espera := time.Second
	var e interface{ Espera() time.Duration }
	if errors.As(err, &e) && e.Espera() > 0 {
		espera = e.Espera()
	}
	return p.Outbox.Retry(ctx, job.ID, job.Intentos, p.now().Add(espera), err.Error())
}

func (p *ProcesadorEnvio) reintentarOFallar(ctx context.Context, job ports.OutboxJob, errMsg string) error {
	intentos := job.Intentos + 1
	max := p.MaxIntentos
	if max <= 0 {
		max = 5
	}
	if intentos >= max {
		return p.Outbox.Fail(ctx, job.ID, errMsg)
	}
	backoff := CalcularBackoff(intentos, p.BackoffBase)
	disponible := p.now().Add(backoff)
	return p.Outbox.Retry(ctx, job.ID, intentos, disponible, errMsg)
}

func (p *ProcesadorEnvio) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

// reponerStock devuelve al almacén lo del comprobante. Es idempotente; si
// falla queda en el log y el administrador puede ajustar el stock a mano.
func (p *ProcesadorEnvio) reponerStock(ctx context.Context, comprobanteID, motivo string) {
	if p.Stock == nil {
		return
	}
	if err := p.Stock.Reponer(ctx, comprobanteID, motivo); err != nil {
		log.Printf("worker: reponer stock de %s: %v", comprobanteID, err)
	}
}

// guardarRespuesta guarda código y mensaje de SUNAT si el store lo permite.
func (p *ProcesadorEnvio) guardarRespuesta(ctx context.Context, comprobanteID, codigo, mensaje string) {
	g, ok := p.Comprobantes.(interface {
		GuardarRespuestaSunat(ctx context.Context, id, codigo, mensaje string) error
	})
	if !ok || (codigo == "" && mensaje == "") {
		return
	}
	if err := g.GuardarRespuestaSunat(ctx, comprobanteID, codigo, mensaje); err != nil {
		log.Printf("worker: guardar respuesta sunat de %s: %v", comprobanteID, err)
	}
}

func (p *ProcesadorEnvio) emitirWebhook(ctx context.Context, empresaID, comprobanteID, evento string) {
	if p.Webhooks == nil {
		return
	}
	if err := p.Webhooks.EncolarEstadoComprobante(ctx, empresaID, comprobanteID, evento); err != nil {
		log.Printf("worker: webhook %s %s: %v", comprobanteID, evento, err)
	}
}

func (p *ProcesadorEnvio) gateway(ctx context.Context, empresaID string) (ports.SunatGateway, error) {
	if p.SunatFor != nil {
		return p.SunatFor.GatewayFor(ctx, empresaID)
	}
	return p.gatewayDefault()
}

func (p *ProcesadorEnvio) gatewayDefault() (ports.SunatGateway, error) {
	if p.Sunat == nil {
		return nil, fmt.Errorf("gateway SUNAT no configurado")
	}
	return p.Sunat, nil
}
