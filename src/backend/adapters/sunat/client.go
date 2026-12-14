package sunat

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
)

const (
	soapNS    = "http://schemas.xmlsoap.org/soap/envelope/"
	serNS     = "http://service.sunat.gob.pe"
	wsseNS    = "http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd"
	defaultTO = 60 * time.Second
)

var (
	reCreditNote  = regexp.MustCompile(`<(?:[\w-]+:)?CreditNote[\s>]`)
	reInvoiceID   = regexp.MustCompile(`(?s)<(?:[\w-]+:)?ID[^>]*>([^<]+)</(?:[\w-]+:)?ID>`)
	reTypeCode    = regexp.MustCompile(`(?s)<(?:[\w-]+:)?InvoiceTypeCode[^>]*>([^<]+)</(?:[\w-]+:)?InvoiceTypeCode>`)
	reAppResponse = regexp.MustCompile(`(?s)<(?:[\w-]+:)?applicationResponse[^>]*>([^<]+)</(?:[\w-]+:)?applicationResponse>`)
	reFaultString = regexp.MustCompile(`(?s)<(?:[\w-]+:)?faultstring[^>]*>([^<]+)</(?:[\w-]+:)?faultstring>`)
)

// ErrRateLimited se devuelve cuando aún no pasó MinInterval. Envuelve
// ports.ErrGatewayOcupado: el worker reprograma el trabajo sin gastar intento.
var ErrRateLimited = fmt.Errorf("sunat: rate limit local (espere SUNAT_MIN_INTERVAL): %w", ports.ErrGatewayOcupado)

// rateLimitError lleva cuánto falta para el próximo envío permitido.
type rateLimitError struct{ espera time.Duration }

func (e rateLimitError) Error() string         { return ErrRateLimited.Error() }
func (e rateLimitError) Unwrap() error         { return ErrRateLimited }
func (e rateLimitError) Espera() time.Duration { return e.espera }

// fakeFirmaPrefix es la marca que deja firma.Fake en vez de una firma real.
const fakeFirmaPrefix = "SIGNED:"

// ErrXMLSinFirma: el XML se firmó con firma.Fake (la API corre sin certificado)
// y SUNAT lo rechazaría. Configure SUNAT_CERT_PATH/SUNAT_CERT_PASSWORD en la API.
var ErrXMLSinFirma = fmt.Errorf("sunat: el XML no tiene firma digital real (firma fake); configure SUNAT_CERT_PATH y SUNAT_CERT_PASSWORD en la API y reenvíe el comprobante")

// Client habla con billService (beta o producción).
type Client struct {
	Endpoint    string
	RUC         string
	SOLUser     string
	SOLPassword string
	MinInterval time.Duration
	HTTPClient  *http.Client
	Mode        string // beta|production (solo informativo)

	Limiter         ports.RateLimiter
	MaxEnviosDia    int
	GlobalMaxPerMin int
	Namespace       string

	mu       sync.Mutex
	lastCall time.Time
}

func (c *Client) waitRateLimit(ctx context.Context) error {
	if c.Limiter != nil {
		espera, err := c.Limiter.Tomar(ctx, ports.SunatLimit{
			Namespace:       c.Namespace,
			RUC:             c.RUC,
			MinInterval:     c.MinInterval,
			MaxEnviosDia:    c.MaxEnviosDia,
			GlobalMaxPerMin: c.GlobalMaxPerMin,
		})
		if err != nil {
			return err
		}
		if espera > 0 {
			return rateLimitError{espera: espera}
		}
		return nil
	}
	if c.MinInterval <= 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if desde := time.Since(c.lastCall); desde < c.MinInterval {
		return rateLimitError{espera: c.MinInterval - desde}
	}
	c.lastCall = time.Now()
	return nil
}

func (c *Client) http() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: defaultTO}
}

func (c *Client) Enviar(ctx context.Context, comprobanteID string, xmlBytes []byte) (ports.SunatResult, error) {
	if bytes.HasPrefix(xmlBytes, []byte(fakeFirmaPrefix)) {
		// Quitar el prefijo enviaría un XML sin firma, que SUNAT rechaza.
		return ports.SunatResult{}, ErrXMLSinFirma
	}
	fileBase, err := buildFileBase(c.RUC, xmlBytes, comprobanteID)
	if err != nil {
		return ports.SunatResult{}, err
	}
	zipBytes, err := zipXML(fileBase+".xml", xmlBytes)
	if err != nil {
		return ports.SunatResult{}, err
	}
	return c.sendBill(ctx, fileBase+".zip", zipBytes)
}

// EnviarResumen manda un resumen diario (RC) o una comunicación de baja (RA)
// firmados con sendSummary. SUNAT solo responde un ticket; el resultado se
// consulta después con ConsultarTicket.
func (c *Client) EnviarResumen(ctx context.Context, xmlBytes []byte) (string, error) {
	if bytes.HasPrefix(xmlBytes, []byte(fakeFirmaPrefix)) {
		return "", ErrXMLSinFirma
	}
	m := reInvoiceID.FindStringSubmatch(string(xmlBytes))
	if len(m) != 2 || c.RUC == "" {
		return "", fmt.Errorf("sunat: no se pudo armar nombre de archivo del resumen")
	}
	fileBase := c.RUC + "-" + strings.TrimSpace(m[1])
	zipBytes, err := zipXML(fileBase+".xml", xmlBytes)
	if err != nil {
		return "", err
	}
	if err := c.waitRateLimit(ctx); err != nil {
		return "", err
	}
	body := buildEnvelope(c.RUC, c.SOLUser, c.SOLPassword, "sendSummary",
		fmt.Sprintf(`<fileName>%s</fileName><contentFile>%s</contentFile>`,
			xmlEscape(fileBase+".zip"), base64.StdEncoding.EncodeToString(zipBytes)))
	status, raw, err := c.post(ctx, body)
	if err != nil {
		return "", fmt.Errorf("sunat sendSummary: %w", err)
	}
	return parseSendSummaryResponse(status, raw)
}

// ConsultarTicket consulta con getStatus el resultado de un sendSummary. No
// pasa por el límite de ritmo: es una consulta, no un envío.
func (c *Client) ConsultarTicket(ctx context.Context, ticket string) (ports.TicketResult, error) {
	ticket = strings.TrimSpace(ticket)
	if ticket == "" {
		return ports.TicketResult{}, fmt.Errorf("sunat getStatus: ticket vacío")
	}
	body := buildEnvelope(c.RUC, c.SOLUser, c.SOLPassword, "getStatus",
		fmt.Sprintf(`<ticket>%s</ticket>`, xmlEscape(ticket)))
	status, raw, err := c.post(ctx, body)
	if err != nil {
		return ports.TicketResult{}, fmt.Errorf("sunat getStatus: %w", err)
	}
	return parseGetStatusResponse(status, raw)
}

func (c *Client) post(ctx context.Context, body []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "text/xml; charset=utf-8")
	req.Header.Set("SOAPAction", `""`)
	// Sin Basic auth: la credencial va en WS-Security. Con la cabecera Basic,
	// getStatus en e-beta responde un error interno ("Convert HTTP produced
	// invalid XML", código 200) en vez del CDR.
	res, err := c.http().Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return 0, nil, err
	}
	return res.StatusCode, raw, nil
}

var (
	reTicket     = regexp.MustCompile(`(?s)<(?:[\w-]+:)?ticket[^>]*>([^<]+)</(?:[\w-]+:)?ticket>`)
	reStatusCode = regexp.MustCompile(`(?s)<(?:[\w-]+:)?statusCode[^>]*>([^<]+)</(?:[\w-]+:)?statusCode>`)
	reContent    = regexp.MustCompile(`(?s)<(?:[\w-]+:)?content[^>]*>([^<]+)</(?:[\w-]+:)?content>`)
	reFaultCode  = regexp.MustCompile(`(?s)<(?:[\w-]+:)?faultcode[^>]*>([^<]+)</(?:[\w-]+:)?faultcode>`)
)

// ErrTicketRechazadoEnvio indica que SUNAT rechazó el sendSummary sin dar
// ticket (SOAP fault: credenciales, nombre de archivo, XML inválido…).
type ErrTicketRechazadoEnvio struct{ Codigo, Mensaje string }

func (e ErrTicketRechazadoEnvio) Unwrap() error { return ports.ErrSunatRechazoEnvio }

// Detalle expone código y mensaje de SUNAT sin que app importe este paquete.
func (e ErrTicketRechazadoEnvio) Detalle() (string, string) { return e.Codigo, e.Mensaje }

func (e ErrTicketRechazadoEnvio) Error() string {
	return fmt.Sprintf("sunat sendSummary rechazado (%s): %s", e.Codigo, e.Mensaje)
}

func parseSendSummaryResponse(status int, raw []byte) (string, error) {
	s := string(raw)
	if m := reFaultString.FindStringSubmatch(s); len(m) == 2 {
		codigo := "SOAP_FAULT"
		if fc := reFaultCode.FindStringSubmatch(s); len(fc) == 2 {
			codigo = faultCodigo(fc[1])
		}
		return "", ErrTicketRechazadoEnvio{Codigo: codigo, Mensaje: html.UnescapeString(strings.TrimSpace(m[1]))}
	}
	if m := reTicket.FindStringSubmatch(s); len(m) == 2 {
		return strings.TrimSpace(m[1]), nil
	}
	if status >= 400 {
		return "", fmt.Errorf("sunat: HTTP %d: %s", status, truncate(s, 300))
	}
	return "", fmt.Errorf("sunat: respuesta sin ticket: %s", truncate(s, 300))
}

// parseGetStatusResponse interpreta statusCode: 0 procesado (ver CDR),
// 98 en proceso, 99 procesado con errores.
func parseGetStatusResponse(status int, raw []byte) (ports.TicketResult, error) {
	s := string(raw)
	if m := reFaultString.FindStringSubmatch(s); len(m) == 2 {
		codigo := "SOAP_FAULT"
		if fc := reFaultCode.FindStringSubmatch(s); len(fc) == 2 {
			codigo = faultCodigo(fc[1])
		}
		return ports.TicketResult{}, fmt.Errorf("sunat getStatus (%s): %s", codigo, html.UnescapeString(strings.TrimSpace(m[1])))
	}
	m := reStatusCode.FindStringSubmatch(s)
	if len(m) != 2 {
		if status >= 400 {
			return ports.TicketResult{}, fmt.Errorf("sunat: HTTP %d: %s", status, truncate(s, 300))
		}
		return ports.TicketResult{}, fmt.Errorf("sunat: getStatus sin statusCode: %s", truncate(s, 300))
	}
	code := strings.TrimSpace(m[1])
	switch code {
	case "98":
		return ports.TicketResult{Estado: ports.TicketEnProceso, Codigo: code, Mensaje: "en proceso"}, nil
	case "0", "99":
	default:
		// Por ejemplo 0127 "El ticket no existe": content trae texto, no un CDR.
		msg := ""
		if c := reContent.FindStringSubmatch(s); len(c) == 2 {
			msg = html.UnescapeString(strings.TrimSpace(c[1]))
		}
		return ports.TicketResult{}, fmt.Errorf("sunat getStatus (%s): %s", code, msg)
	}

	var cdr []byte
	if c := reContent.FindStringSubmatch(s); len(c) == 2 {
		data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(c[1]))
		if err != nil {
			return ports.TicketResult{}, fmt.Errorf("sunat: decode CDR de ticket: %w", err)
		}
		cdr = data
	}
	if len(cdr) == 0 {
		if code == "0" {
			return ports.TicketResult{}, fmt.Errorf("sunat: getStatus 0 sin CDR")
		}
		return ports.TicketResult{Estado: ports.TicketRechazado, Codigo: code, Mensaje: "procesado con errores (sin CDR)"}, nil
	}
	cdrXML, err := extraerCDR(cdr)
	if err != nil {
		return ports.TicketResult{}, err
	}
	aceptado, codigo, mensaje, err := interpretCDR(cdrXML)
	if err != nil {
		return ports.TicketResult{}, err
	}
	estado := ports.TicketRechazado
	if aceptado && code == "0" {
		estado = ports.TicketAceptado
	}
	return ports.TicketResult{Estado: estado, Codigo: codigo, Mensaje: mensaje, CDR: cdr}, nil
}

// faultCodigo deja solo el número de "soap-env:Client.0127" -> "0127".
func faultCodigo(fc string) string {
	fc = strings.TrimSpace(fc)
	if i := strings.LastIndex(fc, "."); i >= 0 && i+1 < len(fc) {
		return fc[i+1:]
	}
	return fc
}

func (c *Client) sendBill(ctx context.Context, fileName string, zipContent []byte) (ports.SunatResult, error) {
	if err := c.waitRateLimit(ctx); err != nil {
		return ports.SunatResult{}, err
	}

	body := buildSendBillEnvelope(c.RUC, c.SOLUser, c.SOLPassword, fileName, zipContent)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(body))
	if err != nil {
		return ports.SunatResult{}, err
	}
	req.Header.Set("Content-Type", "text/xml; charset=utf-8")
	req.Header.Set("SOAPAction", `""`)
	req.SetBasicAuth(c.RUC+c.SOLUser, c.SOLPassword)

	res, err := c.http().Do(req)
	if err != nil {
		return ports.SunatResult{}, fmt.Errorf("sunat sendBill: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return ports.SunatResult{}, err
	}
	return parseSendBillResponse(res.StatusCode, raw)
}

func buildSendBillEnvelope(ruc, user, password, fileName string, zipContent []byte) []byte {
	return buildEnvelope(ruc, user, password, "sendBill",
		fmt.Sprintf(`<fileName>%s</fileName><contentFile>%s</contentFile>`,
			xmlEscape(fileName), base64.StdEncoding.EncodeToString(zipContent)))
}

// buildEnvelope arma el sobre SOAP de billService con WS-Security
// (usuario = RUC + usuario SOL secundario).
func buildEnvelope(ruc, user, password, operacion, cuerpo string) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	b.WriteString(`<soapenv:Envelope xmlns:soapenv="` + soapNS + `" xmlns:ser="` + serNS + `" xmlns:wsse="` + wsseNS + `">`)
	b.WriteString(`<soapenv:Header><wsse:Security>`)
	b.WriteString(`<wsse:UsernameToken>`)
	fmt.Fprintf(&b, `<wsse:Username>%s</wsse:Username>`, xmlEscape(ruc+user))
	fmt.Fprintf(&b, `<wsse:Password>%s</wsse:Password>`, xmlEscape(password))
	b.WriteString(`</wsse:UsernameToken></wsse:Security></soapenv:Header>`)
	fmt.Fprintf(&b, `<soapenv:Body><ser:%s>%s</ser:%s></soapenv:Body></soapenv:Envelope>`, operacion, cuerpo, operacion)
	return []byte(b.String())
}

func parseSendBillResponse(status int, raw []byte) (ports.SunatResult, error) {
	s := string(raw)
	if m := reFaultString.FindStringSubmatch(s); len(m) == 2 {
		msg := strings.TrimSpace(m[1])
		return ports.SunatResult{Aceptado: false, Codigo: "SOAP_FAULT", Mensaje: msg}, nil
	}
	if m := reAppResponse.FindStringSubmatch(s); len(m) == 2 {
		cdr, err := base64.StdEncoding.DecodeString(strings.TrimSpace(m[1]))
		if err != nil {
			return ports.SunatResult{}, fmt.Errorf("sunat: decode CDR: %w", err)
		}
		cdrXML, err := extraerCDR(cdr)
		if err != nil {
			return ports.SunatResult{}, err
		}
		aceptado, codigo, mensaje, err := interpretCDR(cdrXML)
		if err != nil {
			return ports.SunatResult{}, err
		}
		// Se guarda el CDR tal como lo entregó SUNAT (normalmente R-….zip):
		// es la constancia que debe conservarse.
		return ports.SunatResult{Aceptado: aceptado, Codigo: codigo, Mensaje: mensaje, CDR: cdr}, nil
	}
	if status >= 400 {
		return ports.SunatResult{}, fmt.Errorf("sunat: HTTP %d: %s", status, truncate(s, 300))
	}
	return ports.SunatResult{}, fmt.Errorf("sunat: respuesta sin applicationResponse: %s", truncate(s, 300))
}

var (
	reCDRCode = regexp.MustCompile(`(?s)<(?:[\w-]+:)?ResponseCode[^>]*>([^<]+)</(?:[\w-]+:)?ResponseCode>`)
	reCDRDesc = regexp.MustCompile(`(?s)<(?:[\w-]+:)?Description[^>]*>([^<]+)</(?:[\w-]+:)?Description>`)
)

// ErrCDRSinRespuesta: el CDR no trae ResponseCode. No se puede asumir que el
// comprobante fue aceptado; el envío queda como error reintentable.
var ErrCDRSinRespuesta = fmt.Errorf("sunat: CDR sin ResponseCode")

// interpretCDR lee ResponseCode y Description del XML del CDR.
// ResponseCode 0 = aceptado; cualquier otro = rechazo u observación.
func interpretCDR(cdrXML []byte) (aceptado bool, codigo, mensaje string, err error) {
	m := reCDRCode.FindStringSubmatch(string(cdrXML))
	if len(m) != 2 {
		return false, "", "", ErrCDRSinRespuesta
	}
	codigo = strings.TrimSpace(m[1])
	mensaje = "CDR recibido"
	if d := reCDRDesc.FindStringSubmatch(string(cdrXML)); len(d) == 2 {
		mensaje = strings.TrimSpace(d[1])
	}
	aceptado = codigo == "0" || codigo == "00"
	return aceptado, codigo, mensaje, nil
}

// extraerCDR devuelve el XML del CDR. SUNAT lo entrega como un ZIP
// (R-RUC-TT-SERIE-NUM.zip) con un único XML dentro; si los bytes no son un
// ZIP, se asume que ya son el XML.
func extraerCDR(cdr []byte) ([]byte, error) {
	if !bytes.HasPrefix(cdr, []byte("PK\x03\x04")) {
		return cdr, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(cdr), int64(len(cdr)))
	if err != nil {
		return nil, fmt.Errorf("sunat: CDR zip ilegible: %w", err)
	}
	for _, f := range zr.File {
		if !strings.HasSuffix(strings.ToLower(f.Name), ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("sunat: abrir CDR: %w", err)
		}
		defer rc.Close()
		data, err := io.ReadAll(io.LimitReader(rc, 8<<20))
		if err != nil {
			return nil, fmt.Errorf("sunat: leer CDR: %w", err)
		}
		return data, nil
	}
	return nil, fmt.Errorf("sunat: el zip del CDR no contiene XML")
}

func zipXML(name string, xmlBytes []byte) ([]byte, error) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create(name)
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(xmlBytes); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildFileBase(ruc string, xmlBytes []byte, fallbackID string) (string, error) {
	tipo := "01"
	if m := reTypeCode.FindStringSubmatch(string(xmlBytes)); len(m) == 2 {
		tipo = strings.TrimSpace(m[1])
	} else if reCreditNote.Match(xmlBytes) {
		// La nota de crédito no lleva InvoiceTypeCode: su tipo (07) sale de la raíz.
		tipo = "07"
	}
	id := fallbackID
	if m := reInvoiceID.FindStringSubmatch(string(xmlBytes)); len(m) == 2 {
		id = strings.TrimSpace(m[1])
	}
	id = strings.ReplaceAll(id, " ", "")
	if ruc == "" || id == "" {
		return "", fmt.Errorf("sunat: no se pudo armar nombre de archivo (ruc/id)")
	}
	return fmt.Sprintf("%s-%s-%s", ruc, tipo, id), nil
}

func xmlEscape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// Ensure Client implements the port.
var _ ports.SunatGateway = (*Client)(nil)
