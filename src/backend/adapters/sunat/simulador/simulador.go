// Package simulador imita el servicio billService de SUNAT (operación
// sendBill) para probar FlowFacture de punta a punta sin depender de SUNAT:
// sin credenciales reales, sin límite de uso y sin Internet.
//
// Hace lo mismo que SUNAT en lo que FlowFacture necesita verificar:
//   - autentica con WS-Security (usuario = RUC + usuario SOL);
//   - exige el nombre RUC-TT-SERIE-NUMERO.zip y un único XML con el mismo nombre;
//   - verifica la firma XMLDSig dentro de ext:ExtensionContent;
//   - aplica reglas de negocio básicas (RUC, número, tipo, serie, cliente, totales, fecha);
//   - detecta reenvíos (mismo contenido: devuelve el mismo CDR; otro contenido: error);
//   - responde con un CDR (ApplicationResponse UBL) comprimido en ZIP y en Base64.
//
// Además permite inyectar latencia y fallas (HTTP 503) para probar la
// resiliencia del worker.
//
// No reemplaza la homologación: SUNAT valida cientos de reglas más. Los códigos
// de respuesta siguen los rangos de SUNAT (01xx-1999 excepción, 2000-3999
// rechazo, 0 aceptado), pero la tabla es propia del simulador; ver codigos.go.
package simulador

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
	"github.com/shopspring/decimal"
)

// zonaPeru: SUNAT compara fechas en hora de Perú (UTC-5, sin horario de verano).
var zonaPeru = time.FixedZone("PET", -5*60*60)

// reArchivo: RUC (11) - tipo (01 factura, 03 boleta, 07 NC, 08 ND) - serie (4) - número.
var reArchivo = regexp.MustCompile(`^(\d{11})-(01|03|07|08)-([A-Z0-9]{4})-(\d{1,8})\.zip$`)

// Config ajusta el comportamiento del simulador.
type Config struct {
	// Usuario y Clave del usuario SOL esperado. Vacíos: acepta cualquier
	// usuario con RUC de 11 dígitos y clave no vacía (como el ambiente beta).
	Usuario string
	Clave   string
	// Latencia que se agrega a cada respuesta.
	Latencia time.Duration
	// TasaFalla entre 0 y 1: probabilidad de responder HTTP 503.
	TasaFalla float64

	Now  func() time.Time
	Rand func() float64
}

// Servidor es un http.Handler que atiende sendBill.
type Servidor struct {
	cfg Config

	mu        sync.Mutex
	aceptados map[string]registro // por nombre base RUC-TT-SERIE-NUM
	historial []Evento
	stats     Estadisticas
}

type registro struct {
	hash [32]byte
	cdr  []byte
}

// Evento es una línea del historial que muestra GET /estado.
type Evento struct {
	Hora    time.Time `json:"hora"`
	Archivo string    `json:"archivo"`
	Codigo  string    `json:"codigo"`
	Mensaje string    `json:"mensaje"`
}

// Estadisticas resume lo atendido desde que arrancó.
type Estadisticas struct {
	Recibidos   int `json:"recibidos"`
	Aceptados   int `json:"aceptados"`
	Rechazados  int `json:"rechazados"`
	Excepciones int `json:"excepciones"`
	Fallas      int `json:"fallas_inyectadas"`
}

// Nuevo crea un simulador listo para usar como http.Handler.
func Nuevo(cfg Config) *Servidor {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Rand == nil {
		cfg.Rand = rand.Float64
	}
	return &Servidor{cfg: cfg, aceptados: map[string]registro{}}
}

// ServeHTTP atiende:
//
//	POST /            y POST /billService → sendBill (SOAP 1.1)
//	GET  /estado      → estadísticas e historial en JSON
//	GET  /health      → 200
func (s *Servidor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/health":
		_, _ = w.Write([]byte("ok"))
	case r.Method == http.MethodGet && r.URL.Path == "/estado":
		s.mu.Lock()
		out := struct {
			Estadisticas
			Historial []Evento `json:"historial"`
		}{s.stats, append([]Evento(nil), s.historial...)}
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	case r.Method == http.MethodPost:
		s.sendBill(w, r)
	default:
		http.Error(w, "use POST con un sobre SOAP sendBill", http.StatusMethodNotAllowed)
	}
}

// sobre es lo que se lee del SOAP. encoding/xml compara por nombre local, así
// que acepta cualquier prefijo de namespace.
type sobre struct {
	Header struct {
		Security struct {
			UsernameToken struct {
				Username string `xml:"Username"`
				Password string `xml:"Password"`
			} `xml:"UsernameToken"`
		} `xml:"Security"`
	} `xml:"Header"`
	Body struct {
		SendBill *struct {
			FileName    string `xml:"fileName"`
			ContentFile string `xml:"contentFile"`
		} `xml:"sendBill"`
	} `xml:"Body"`
}

func (s *Servidor) sendBill(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Latencia > 0 {
		select {
		case <-time.After(s.cfg.Latencia):
		case <-r.Context().Done():
			return
		}
	}

	s.mu.Lock()
	s.stats.Recibidos++
	falla := s.cfg.TasaFalla > 0 && s.cfg.Rand() < s.cfg.TasaFalla
	if falla {
		s.stats.Fallas++
	}
	s.mu.Unlock()
	if falla {
		// Simula una caída del servicio: el cliente debe reintentar.
		http.Error(w, "simulador: servicio no disponible (falla inyectada)", http.StatusServiceUnavailable)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 10<<20))
	if err != nil {
		s.excepcion(w, "", ExcSobre, "no se pudo leer el cuerpo")
		return
	}
	var env sobre
	if err := xml.Unmarshal(body, &env); err != nil {
		s.excepcion(w, "", ExcSobre, err.Error())
		return
	}
	if env.Body.SendBill == nil {
		s.excepcion(w, "", ExcOperacion, "")
		return
	}
	archivo := strings.TrimSpace(env.Body.SendBill.FileName)

	rucUsuario, ok := s.autenticar(env.Header.Security.UsernameToken.Username, env.Header.Security.UsernameToken.Password)
	if !ok {
		s.excepcion(w, archivo, ExcAutenticacion, "")
		return
	}

	m := reArchivo.FindStringSubmatch(archivo)
	if m == nil {
		s.excepcion(w, archivo, ExcNombreArchivo, archivo)
		return
	}
	base := strings.TrimSuffix(archivo, ".zip")
	nombre := nombreArchivo{ruc: m[1], tipo: m[2], serie: m[3], numero: strings.TrimLeft(m[4], "0")}

	zipBytes, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(env.Body.SendBill.ContentFile), ""))
	if err != nil || len(zipBytes) == 0 {
		s.excepcion(w, archivo, ExcZip, "contentFile no es Base64 válido")
		return
	}
	xmlBytes, exc, detalle := leerZip(zipBytes, base+".xml")
	if exc != nil {
		s.excepcion(w, archivo, *exc, detalle)
		return
	}

	hash := sha256.Sum256(xmlBytes)
	s.mu.Lock()
	previo, existe := s.aceptados[base]
	s.mu.Unlock()
	if existe {
		if previo.hash == hash {
			// Reenvío idéntico: mismo CDR, como si fuera una consulta.
			s.registrar(archivo, "0", "reenvío idéntico: se devuelve el CDR original")
			s.responderCDR(w, previo.cdr)
			return
		}
		s.excepcion(w, archivo, ExcDuplicado, nombre.id())
		return
	}

	codigo := s.validar(xmlBytes, nombre, rucUsuario)
	mensaje := codigo.Mensaje
	if codigo == Aceptado {
		mensaje = fmt.Sprintf("La %s numero %s, ha sido aceptada", nombreTipo(nombre.tipo), nombre.id())
	}
	cdr, err := construirCDR(base, nombre, codigo.Numero, mensaje, s.cfg.Now())
	if err != nil {
		s.excepcion(w, archivo, ExcSobre, err.Error())
		return
	}

	s.mu.Lock()
	if codigo == Aceptado {
		s.aceptados[base] = registro{hash: hash, cdr: cdr}
		s.stats.Aceptados++
	} else {
		s.stats.Rechazados++
	}
	s.mu.Unlock()
	s.registrar(archivo, codigo.Numero, mensaje)
	s.responderCDR(w, cdr)
}

// autenticar devuelve el RUC del usuario (los 11 primeros dígitos).
func (s *Servidor) autenticar(usuario, clave string) (string, bool) {
	usuario = strings.TrimSpace(usuario)
	if len(usuario) <= 11 || !soloDigitos(usuario[:11]) || clave == "" {
		return "", false
	}
	if s.cfg.Usuario != "" && !strings.EqualFold(usuario[11:], s.cfg.Usuario) {
		return "", false
	}
	if s.cfg.Clave != "" && clave != s.cfg.Clave {
		return "", false
	}
	return usuario[:11], true
}

type nombreArchivo struct{ ruc, tipo, serie, numero string }

func (n nombreArchivo) id() string { return n.serie + "-" + n.numero }

func leerZip(data []byte, esperado string) ([]byte, *Codigo, string) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		c := ExcZip
		return nil, &c, err.Error()
	}
	if len(zr.File) != 1 || zr.File[0].Name != esperado {
		c := ExcContenidoZip
		nombres := make([]string, 0, len(zr.File))
		for _, f := range zr.File {
			nombres = append(nombres, f.Name)
		}
		return nil, &c, fmt.Sprintf("se esperaba %s; contiene %v", esperado, nombres)
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		c := ExcZip
		return nil, &c, err.Error()
	}
	defer rc.Close()
	x, err := io.ReadAll(io.LimitReader(rc, 10<<20))
	if err != nil || len(bytes.TrimSpace(x)) == 0 {
		c := ExcContenidoZip
		return nil, &c, "XML vacío"
	}
	return x, nil, ""
}

// validar aplica firma y reglas de negocio. Devuelve Aceptado o el rechazo.
func (s *Servidor) validar(xmlBytes []byte, n nombreArchivo, rucUsuario string) Codigo {
	if c := verificarFirma(xmlBytes, s.cfg.Now()); c != Aceptado {
		return c
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(xmlBytes); err != nil || doc.Root() == nil {
		return RechXML
	}
	root := doc.Root()

	if texto(root, "UBLVersionID") != "2.1" || texto(root, "CustomizationID") != "2.0" {
		return RechVersion
	}
	if id := texto(root, "ID"); normalizarID(id) != normalizarID(n.id()) {
		return RechNumero
	}
	tipoDoc := texto(root, "InvoiceTypeCode")
	if root.Tag == "CreditNote" {
		tipoDoc = "07"
	}
	if tipoDoc != n.tipo {
		return RechTipo
	}
	rucEmisor := texto(root, "AccountingSupplierParty", "Party", "PartyIdentification", "ID")
	if rucEmisor != n.ruc || rucEmisor != rucUsuario {
		return RechRUCEmisor
	}
	if (n.tipo == "01" && !strings.HasPrefix(n.serie, "F")) || (n.tipo == "03" && !strings.HasPrefix(n.serie, "B")) {
		return RechSerie
	}
	if n.tipo == "01" {
		cli := buscar(root, "AccountingCustomerParty", "Party", "PartyIdentification", "ID")
		if cli == nil || cli.SelectAttrValue("schemeID", "") != "6" {
			return RechClienteFactura
		}
	}
	if c := validarTotales(root); c != Aceptado {
		return c
	}
	fecha, err := time.ParseInLocation("2006-01-02", texto(root, "IssueDate"), zonaPeru)
	if err != nil {
		return RechFecha
	}
	hoy := s.cfg.Now().In(zonaPeru)
	if fecha.After(time.Date(hoy.Year(), hoy.Month(), hoy.Day(), 0, 0, 0, 0, zonaPeru)) {
		return RechFecha
	}
	return Aceptado
}

// verificarFirma exige un ds:Signature en ext:UBLExtensions/…/ext:ExtensionContent
// y lo valida con el certificado que trae el propio XML (como el ambiente beta,
// acepta certificados autofirmados, pero no vencidos).
func verificarFirma(xmlBytes []byte, ahora time.Time) Codigo {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(xmlBytes); err != nil || doc.Root() == nil {
		return RechXML
	}
	root := doc.Root()
	sig := buscar(root, "UBLExtensions", "UBLExtension", "ExtensionContent", "Signature")
	if sig == nil || sig.NamespaceURI() != dsig.Namespace {
		return RechSinFirma
	}
	certEl := descendiente(sig, "X509Certificate")
	if certEl == nil {
		return RechSinFirma
	}
	der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(certEl.Text()), ""))
	if err != nil {
		return RechFirmaInvalida
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return RechFirmaInvalida
	}
	vctx := dsig.NewDefaultValidationContext(&dsig.MemoryX509CertificateStore{Roots: []*x509.Certificate{cert}})
	vctx.Clock = dsig.NewFakeClockAt(ahora)
	if _, err := vctx.Validate(root); err != nil {
		return RechFirmaInvalida
	}
	return Aceptado
}

// validarTotales: suma de líneas = LineExtensionAmount, suma de IGV de líneas =
// TaxTotal y PayableAmount = valor de venta + impuestos.
func validarTotales(root *etree.Element) Codigo {
	valorVenta, ok1 := importe(texto(root, "LegalMonetaryTotal", "LineExtensionAmount"))
	pagable, ok2 := importe(texto(root, "LegalMonetaryTotal", "PayableAmount"))
	impuestos, ok3 := importe(texto(root, "TaxTotal", "TaxAmount"))
	if !ok1 || !ok2 || !ok3 {
		return RechTotales
	}
	sumaVenta, sumaIGV := decimal.Zero, decimal.Zero
	lineas := 0
	for _, l := range root.ChildElements() {
		if l.Tag != "InvoiceLine" {
			continue
		}
		lineas++
		v, okv := importe(texto(l, "LineExtensionAmount"))
		i, oki := importe(texto(l, "TaxTotal", "TaxAmount"))
		if !okv || !oki {
			return RechTotales
		}
		sumaVenta = sumaVenta.Add(v)
		sumaIGV = sumaIGV.Add(i)
	}
	if lineas == 0 ||
		!sumaVenta.Equal(valorVenta) ||
		!sumaIGV.Equal(impuestos) ||
		!valorVenta.Add(impuestos).Equal(pagable) {
		return RechTotales
	}
	return Aceptado
}

func (s *Servidor) excepcion(w http.ResponseWriter, archivo string, c Codigo, detalle string) {
	s.mu.Lock()
	s.stats.Excepciones++
	s.mu.Unlock()
	msg := c.Mensaje
	if detalle != "" {
		msg += " (" + detalle + ")"
	}
	s.registrar(archivo, c.Numero, msg)
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><soap-env:Envelope xmlns:soap-env="http://schemas.xmlsoap.org/soap/envelope/"><soap-env:Body><soap-env:Fault><faultcode>soap-env:Client.%s</faultcode><faultstring>%s - %s</faultstring></soap-env:Fault></soap-env:Body></soap-env:Envelope>`,
		c.Numero, c.Numero, escapar(msg))
}

func (s *Servidor) responderCDR(w http.ResponseWriter, cdrZip []byte) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><soap-env:Envelope xmlns:soap-env="http://schemas.xmlsoap.org/soap/envelope/"><soap-env:Header/><soap-env:Body><br:sendBillResponse xmlns:br="http://service.sunat.gob.pe"><applicationResponse>%s</applicationResponse></br:sendBillResponse></soap-env:Body></soap-env:Envelope>`,
		base64.StdEncoding.EncodeToString(cdrZip))
}

func (s *Servidor) registrar(archivo, codigo, mensaje string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.historial = append(s.historial, Evento{Hora: s.cfg.Now(), Archivo: archivo, Codigo: codigo, Mensaje: mensaje})
	if len(s.historial) > 100 {
		s.historial = s.historial[len(s.historial)-100:]
	}
	log.Printf("sunat-sim: %s → %s %s", archivo, codigo, mensaje)
}

// construirCDR arma el ApplicationResponse y lo comprime como R-<base>.zip.
// El CDR del simulador no va firmado y lo dice en cbc:Note.
func construirCDR(base string, n nombreArchivo, codigo, mensaje string, ahora time.Time) ([]byte, error) {
	t := ahora.In(zonaPeru)
	var x bytes.Buffer
	x.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	x.WriteString(`<ar:ApplicationResponse xmlns:ar="urn:oasis:names:specification:ubl:schema:xsd:ApplicationResponse-2" xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2" xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">`)
	x.WriteString(`<cbc:UBLVersionID>2.0</cbc:UBLVersionID><cbc:CustomizationID>1.0</cbc:CustomizationID>`)
	fmt.Fprintf(&x, `<cbc:ID>%d</cbc:ID>`, t.UnixNano())
	fmt.Fprintf(&x, `<cbc:IssueDate>%s</cbc:IssueDate><cbc:IssueTime>%s</cbc:IssueTime>`, t.Format("2006-01-02"), t.Format("15:04:05"))
	fmt.Fprintf(&x, `<cbc:ResponseDate>%s</cbc:ResponseDate><cbc:ResponseTime>%s</cbc:ResponseTime>`, t.Format("2006-01-02"), t.Format("15:04:05"))
	x.WriteString(`<cbc:Note>CDR generado por el simulador local de FlowFacture. No tiene validez tributaria.</cbc:Note>`)
	x.WriteString(`<cac:SenderParty><cac:PartyIdentification><cbc:ID>SIMULADOR</cbc:ID></cac:PartyIdentification></cac:SenderParty>`)
	fmt.Fprintf(&x, `<cac:ReceiverParty><cac:PartyIdentification><cbc:ID>%s</cbc:ID></cac:PartyIdentification></cac:ReceiverParty>`, n.ruc)
	x.WriteString(`<cac:DocumentResponse><cac:Response>`)
	fmt.Fprintf(&x, `<cbc:ReferenceID>%s</cbc:ReferenceID><cbc:ResponseCode>%s</cbc:ResponseCode><cbc:Description>%s</cbc:Description>`,
		n.id(), codigo, escapar(mensaje))
	x.WriteString(`</cac:Response>`)
	fmt.Fprintf(&x, `<cac:DocumentReference><cbc:ID>%s</cbc:ID></cac:DocumentReference>`, n.id())
	x.WriteString(`</cac:DocumentResponse></ar:ApplicationResponse>`)

	var z bytes.Buffer
	zw := zip.NewWriter(&z)
	f, err := zw.CreateHeader(&zip.FileHeader{Name: "R-" + base + ".xml", Method: zip.Deflate, Modified: t})
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(x.Bytes()); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return z.Bytes(), nil
}

// --- utilidades de XML (por nombre local, sin depender del prefijo) ---

func buscar(el *etree.Element, ruta ...string) *etree.Element {
	actual := el
	for _, tag := range ruta {
		var sig *etree.Element
		for _, c := range actual.ChildElements() {
			if c.Tag == tag {
				sig = c
				break
			}
		}
		if sig == nil {
			return nil
		}
		actual = sig
	}
	return actual
}

func texto(el *etree.Element, ruta ...string) string {
	if e := buscar(el, ruta...); e != nil {
		return strings.TrimSpace(e.Text())
	}
	return ""
}

func descendiente(el *etree.Element, tag string) *etree.Element {
	for _, c := range el.ChildElements() {
		if c.Tag == tag {
			return c
		}
		if d := descendiente(c, tag); d != nil {
			return d
		}
	}
	return nil
}

func importe(s string) (decimal.Decimal, bool) {
	d, err := decimal.NewFromString(strings.TrimSpace(s))
	return d, err == nil
}

// normalizarID quita ceros a la izquierda del número: F001-00000007 = F001-7.
func normalizarID(id string) string {
	i := strings.LastIndexByte(id, '-')
	if i < 0 {
		return id
	}
	num := strings.TrimLeft(id[i+1:], "0")
	return id[:i+1] + num
}

func nombreTipo(t string) string {
	switch t {
	case "01":
		return "Factura"
	case "03":
		return "Boleta"
	case "07":
		return "Nota de Credito"
	case "08":
		return "Nota de Debito"
	}
	return "Comprobante"
}

func soloDigitos(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func escapar(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
