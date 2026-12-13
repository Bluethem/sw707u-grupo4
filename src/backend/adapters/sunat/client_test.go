package sunat_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/config"
)

func TestClient_Enviar_SendBillOK(t *testing.T) {
	cdr := []byte(`<ApplicationResponse><cbc:ResponseCode xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">0</cbc:ResponseCode><cbc:Description xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">Aceptado</cbc:Description></ApplicationResponse>`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "sendBill") {
			t.Errorf("expected sendBill in body")
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != "20123456789MODDATOS" || pass != "secret" {
			t.Errorf("basic auth=%q %q ok=%v", user, pass, ok)
		}
		w.Header().Set("Content-Type", "text/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0"?>
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/">
  <soap:Body>
    <sendBillResponse>
      <applicationResponse>` + base64.StdEncoding.EncodeToString(cdr) + `</applicationResponse>
    </sendBillResponse>
  </soap:Body>
</soap:Envelope>`))
	}))
	defer srv.Close()

	c := &sunat.Client{
		Endpoint:    srv.URL,
		RUC:         "20123456789",
		SOLUser:     "MODDATOS",
		SOLPassword: "secret",
		MinInterval: 0,
		HTTPClient:  srv.Client(),
	}
	xml := []byte(`<?xml version="1.0"?><Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"><cbc:ID xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">F001-1</cbc:ID><cbc:InvoiceTypeCode xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">01</cbc:InvoiceTypeCode></Invoice>`)
	res, err := c.Enviar(context.Background(), "c-1", xml)
	if err != nil {
		t.Fatalf("Enviar: %v", err)
	}
	if !res.Aceptado || res.Codigo != "0" {
		t.Fatalf("res=%+v", res)
	}
	if string(res.CDR) != string(cdr) {
		t.Fatalf("CDR mismatch")
	}
}

func TestClient_Enviar_RateLimit(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		cdr := base64.StdEncoding.EncodeToString([]byte(`<ApplicationResponse><ResponseCode>0</ResponseCode></ApplicationResponse>`))
		_, _ = w.Write([]byte(`<Envelope><Body><applicationResponse>` + cdr + `</applicationResponse></Body></Envelope>`))
	}))
	defer srv.Close()

	c := &sunat.Client{
		Endpoint: srv.URL, RUC: "20123456789", SOLUser: "U", SOLPassword: "p",
		MinInterval: 1 * time.Hour, HTTPClient: srv.Client(),
	}
	xml := []byte(`<Invoice><ID>F001-1</ID><InvoiceTypeCode>01</InvoiceTypeCode></Invoice>`)
	if _, err := c.Enviar(context.Background(), "c1", xml); err != nil {
		t.Fatalf("first: %v", err)
	}
	_, err := c.Enviar(context.Background(), "c2", xml)
	if err == nil || !strings.Contains(err.Error(), "rate limit") {
		t.Fatalf("expected rate limit, got %v", err)
	}
	if n != 1 {
		t.Fatalf("server hits=%d want 1", n)
	}
}

func TestClient_Enviar_RechazaXMLConFirmaFake(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
	}))
	defer srv.Close()

	c := &sunat.Client{
		Endpoint: srv.URL, RUC: "20123456789", SOLUser: "U", SOLPassword: "p",
		HTTPClient: srv.Client(),
	}
	xml := []byte(`SIGNED:<Invoice><ID>F001-1</ID><InvoiceTypeCode>01</InvoiceTypeCode></Invoice>`)
	_, err := c.Enviar(context.Background(), "c1", xml)
	if !errors.Is(err, sunat.ErrXMLSinFirma) {
		t.Fatalf("err = %v; want ErrXMLSinFirma", err)
	}
	if hits != 0 {
		t.Fatalf("no debía llamar a SUNAT; hits=%d", hits)
	}
}

func TestClient_EnviarResumen_TicketYConsulta(t *testing.T) {
	cdr := []byte(`<ApplicationResponse><cbc:ResponseCode xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">0</cbc:ResponseCode><cbc:Description xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">El Resumen diario RC-20261213-1, ha sido aceptado</cbc:Description></ApplicationResponse>`)
	var cdrZip bytes.Buffer
	zw := zip.NewWriter(&cdrZip)
	f, _ := zw.Create("R-20123456789-RC-20261213-1.xml")
	_, _ = f.Write(cdr)
	_ = zw.Close()

	consultas := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case strings.Contains(string(body), "<ser:sendSummary>"):
			if !strings.Contains(string(body), "<fileName>20123456789-RC-20261213-1.zip</fileName>") {
				t.Errorf("fileName incorrecto: %s", body)
			}
			if !strings.Contains(string(body), "<wsse:Username>20123456789MODDATOS</wsse:Username>") {
				t.Errorf("falta UsernameToken")
			}
			_, _ = w.Write([]byte(`<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><br:sendSummaryResponse xmlns:br="http://service.sunat.gob.pe"><ticket>1702345678901</ticket></br:sendSummaryResponse></soap:Body></soap:Envelope>`))
		case strings.Contains(string(body), "<ser:getStatus>"):
			if !strings.Contains(string(body), "<ticket>1702345678901</ticket>") {
				t.Errorf("ticket no enviado: %s", body)
			}
			consultas++
			if consultas == 1 {
				_, _ = w.Write([]byte(`<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><br:getStatusResponse xmlns:br="http://service.sunat.gob.pe"><status><statusCode>98</statusCode></status></br:getStatusResponse></soap:Body></soap:Envelope>`))
				return
			}
			_, _ = w.Write([]byte(`<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><br:getStatusResponse xmlns:br="http://service.sunat.gob.pe"><status><content>` +
				base64.StdEncoding.EncodeToString(cdrZip.Bytes()) + `</content><statusCode>0</statusCode></status></br:getStatusResponse></soap:Body></soap:Envelope>`))
		default:
			t.Errorf("operación inesperada: %s", body)
		}
	}))
	defer srv.Close()

	c := &sunat.Client{Endpoint: srv.URL, RUC: "20123456789", SOLUser: "MODDATOS", SOLPassword: "moddatos"}
	xml := []byte(`<SummaryDocuments><ext:UBLExtensions/><cbc:UBLVersionID>2.0</cbc:UBLVersionID><cbc:ID>RC-20261213-1</cbc:ID></SummaryDocuments>`)
	ticket, err := c.EnviarResumen(context.Background(), xml)
	if err != nil || ticket != "1702345678901" {
		t.Fatalf("EnviarResumen: ticket=%q err=%v", ticket, err)
	}

	res, err := c.ConsultarTicket(context.Background(), ticket)
	if err != nil || res.Estado != ports.TicketEnProceso {
		t.Fatalf("primera consulta: %+v err=%v", res, err)
	}
	res, err = c.ConsultarTicket(context.Background(), ticket)
	if err != nil || res.Estado != ports.TicketAceptado || res.Codigo != "0" || len(res.CDR) == 0 {
		t.Fatalf("segunda consulta: %+v err=%v", res, err)
	}
}

func TestClient_EnviarResumen_FaultSinTicket(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><soap:Fault><faultcode>soap:Client.0151</faultcode><faultstring>El nombre del archivo ZIP es incorrecto</faultstring></soap:Fault></soap:Body></soap:Envelope>`))
	}))
	defer srv.Close()
	c := &sunat.Client{Endpoint: srv.URL, RUC: "20123456789", SOLUser: "MODDATOS", SOLPassword: "moddatos"}
	_, err := c.EnviarResumen(context.Background(), []byte(`<VoidedDocuments><cbc:ID>RA-20261213-1</cbc:ID></VoidedDocuments>`))
	var rechazo sunat.ErrTicketRechazadoEnvio
	if !errors.As(err, &rechazo) || rechazo.Codigo != "0151" {
		t.Fatalf("err=%v", err)
	}
}

func TestClient_ConsultarTicket_ProcesadoConErrores(t *testing.T) {
	cdr := []byte(`<ApplicationResponse><cbc:ResponseCode xmlns:cbc="x">2282</cbc:ResponseCode><cbc:Description xmlns:cbc="x">El comprobante ya fue informado</cbc:Description></ApplicationResponse>`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><getStatusResponse><status><content>` +
			base64.StdEncoding.EncodeToString(cdr) + `</content><statusCode>99</statusCode></status></getStatusResponse></soap:Body></soap:Envelope>`))
	}))
	defer srv.Close()
	c := &sunat.Client{Endpoint: srv.URL, RUC: "20123456789", SOLUser: "MODDATOS", SOLPassword: "moddatos"}
	res, err := c.ConsultarTicket(context.Background(), "123")
	if err != nil || res.Estado != ports.TicketRechazado || res.Codigo != "2282" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestNewFromConfig_FakeAndBeta(t *testing.T) {
	sel, err := sunat.NewFromConfig(config.Config{SunatFakeMode: "accept"})
	if err != nil || sel.Mode != "fake" {
		t.Fatalf("sel=%+v err=%v", sel, err)
	}

	sel, err = sunat.NewFromConfig(config.Config{
		SunatRUC: "20123456789", SunatSOLUser: "U", SunatSOLPassword: "p",
		SunatCertPath: "/c.pfx", SunatCertPassword: "x",
		SunatEnv: "beta", SunatMinInterval: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sel.Mode != "beta" || sel.URL != config.DefaultSunatBetaURL {
		t.Fatalf("sel=%+v", sel)
	}
	if _, ok := sel.Gateway.(*sunat.Client); !ok {
		t.Fatalf("gateway type %T", sel.Gateway)
	}
}

func TestNewFromConfig_ProductionBlocked(t *testing.T) {
	_, err := sunat.NewFromConfig(config.Config{
		SunatRUC: "20123456789", SunatSOLUser: "U", SunatSOLPassword: "p",
		SunatCertPath: "/c.pfx", SunatCertPassword: "x",
		SunatEnv: "production", SunatAllowProduction: false,
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

// servidorCDR responde sendBill con el applicationResponse dado (ya en Base64).
func servidorCDR(t *testing.T, appResponse string) (*httptest.Server, *sunat.Client) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<Envelope><Body><applicationResponse>` + appResponse + `</applicationResponse></Body></Envelope>`))
	}))
	t.Cleanup(srv.Close)
	return srv, &sunat.Client{Endpoint: srv.URL, RUC: "20123456789", SOLUser: "U", SOLPassword: "p", HTTPClient: srv.Client()}
}

// SUNAT entrega el CDR dentro de un ZIP. Antes se buscaba ResponseCode en los
// bytes comprimidos, no se encontraba y todo quedaba como aceptado.
func TestClient_Enviar_CDRZipConRechazo(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("R-20123456789-01-F001-1.xml")
	_, _ = f.Write([]byte(`<ar:ApplicationResponse xmlns:ar="x" xmlns:cbc="y"><cbc:ResponseCode>2017</cbc:ResponseCode><cbc:Description>El numero de documento de identidad del receptor debe ser RUC</cbc:Description></ar:ApplicationResponse>`))
	_ = zw.Close()

	_, c := servidorCDR(t, base64.StdEncoding.EncodeToString(buf.Bytes()))
	res, err := c.Enviar(context.Background(), "c1", []byte(`<Invoice><ID>F001-1</ID><InvoiceTypeCode>01</InvoiceTypeCode></Invoice>`))
	if err != nil {
		t.Fatalf("Enviar: %v", err)
	}
	if res.Aceptado || res.Codigo != "2017" || !strings.Contains(res.Mensaje, "debe ser RUC") {
		t.Fatalf("res = %+v; se esperaba rechazo 2017", res)
	}
	if !bytes.Equal(res.CDR, buf.Bytes()) {
		t.Fatal("se debe conservar el CDR original (zip)")
	}
}

func TestClient_Enviar_CDRSinResponseCodeEsError(t *testing.T) {
	_, c := servidorCDR(t, base64.StdEncoding.EncodeToString([]byte(`<ApplicationResponse/>`)))
	_, err := c.Enviar(context.Background(), "c1", []byte(`<Invoice><ID>F001-1</ID><InvoiceTypeCode>01</InvoiceTypeCode></Invoice>`))
	if !errors.Is(err, sunat.ErrCDRSinRespuesta) {
		t.Fatalf("err = %v; want ErrCDRSinRespuesta", err)
	}
}
