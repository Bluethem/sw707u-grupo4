package simulador_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/firma"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat/simulador"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/ubl"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/shopspring/decimal"
)

const rucEmisor = "20100070970"

var ahora = time.Now()

// firmador crea un certificado de prueba con el propio simulador y lo carga
// con el adaptador de firma real.
func firmador(t *testing.T) *firma.PKCS12 {
	t.Helper()
	pfx, err := simulador.GenerarCertificadoPrueba("test", "clave", 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "test.pfx")
	if err := os.WriteFile(path, pfx, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := firma.NewPKCS12FromFile(path, "clave")
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func factura(numero int64, total string) *domain.Comprobante {
	t := decimal.RequireFromString(total)
	vv := t.Div(decimal.RequireFromString("1.18")).Round(2)
	igv := t.Sub(vv)
	return &domain.Comprobante{
		Tipo: domain.TipoFactura, Serie: "F001", Numero: numero,
		CreadoEn:   ahora.Add(-time.Hour),
		Cliente:    &domain.DatosCliente{TipoDoc: "RUC", Numero: "20601234567", RazonSocial: "Cliente SAC"},
		ValorVenta: vv, IGV: igv, Total: t,
		Lineas: []domain.LineaComprobante{{
			Codigo: "P1", Descripcion: "Producto", Unidad: "NIU", Cantidad: 1,
			PrecioUnit: t, Afectacion: domain.AfectacionGravado,
			ValorVenta: vv, IGV: igv, Total: t,
		}},
	}
}

func firmar(t *testing.T, f *firma.PKCS12, c *domain.Comprobante) []byte {
	t.Helper()
	x, err := ubl.Generar(c, rucEmisor, "Empresa Test SAC")
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.FirmarXML(context.Background(), x)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func levantar(t *testing.T, cfg simulador.Config) (*httptest.Server, *sunat.Client) {
	t.Helper()
	if cfg.Now == nil {
		cfg.Now = func() time.Time { return ahora }
	}
	srv := httptest.NewServer(simulador.Nuevo(cfg))
	t.Cleanup(srv.Close)
	return srv, &sunat.Client{
		Endpoint: srv.URL + "/billService", RUC: rucEmisor, SOLUser: "SIMULADOR", SOLPassword: "simulador",
		HTTPClient: srv.Client(),
	}
}

func TestSimulador_AceptaFacturaFirmada(t *testing.T) {
	_, c := levantar(t, simulador.Config{})
	res, err := c.Enviar(context.Background(), "c1", firmar(t, firmador(t), factura(7, "118.00")))
	if err != nil {
		t.Fatalf("Enviar: %v", err)
	}
	if !res.Aceptado || res.Codigo != "0" || !strings.Contains(res.Mensaje, "F001-7, ha sido aceptada") {
		t.Fatalf("res = %+v", res)
	}
	// El CDR llega como R-….zip con el ApplicationResponse dentro.
	zr, err := zip.NewReader(bytes.NewReader(res.CDR), int64(len(res.CDR)))
	if err != nil || len(zr.File) != 1 || zr.File[0].Name != "R-20100070970-01-F001-7.xml" {
		t.Fatalf("CDR zip inesperado: err=%v", err)
	}
}

func TestSimulador_RechazaXMLAlterado(t *testing.T) {
	_, c := levantar(t, simulador.Config{})
	firmado := firmar(t, firmador(t), factura(8, "118.00"))
	alterado := bytes.Replace(firmado, []byte(">Producto<"), []byte(">Producto alterado<"), 1)
	res, err := c.Enviar(context.Background(), "c1", alterado)
	if err != nil {
		t.Fatalf("Enviar: %v", err)
	}
	if res.Aceptado || res.Codigo != "2335" {
		t.Fatalf("res = %+v; se esperaba rechazo 2335", res)
	}
}

func TestSimulador_RechazaXMLSinFirma(t *testing.T) {
	_, c := levantar(t, simulador.Config{})
	sinFirma, err := ubl.Generar(factura(9, "118.00"), rucEmisor, "Empresa Test SAC")
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Enviar(context.Background(), "c1", sinFirma)
	if err != nil {
		t.Fatalf("Enviar: %v", err)
	}
	if res.Aceptado || res.Codigo != "2300" {
		t.Fatalf("res = %+v; se esperaba rechazo 2300", res)
	}
}

func TestSimulador_RechazaTotalesQueNoCuadran(t *testing.T) {
	_, c := levantar(t, simulador.Config{})
	comp := factura(10, "118.00")
	comp.Total = decimal.RequireFromString("200.00") // PayableAmount ≠ valor de venta + IGV
	res, err := c.Enviar(context.Background(), "c1", firmar(t, firmador(t), comp))
	if err != nil {
		t.Fatalf("Enviar: %v", err)
	}
	if res.Aceptado || res.Codigo != "2308" {
		t.Fatalf("res = %+v; se esperaba rechazo 2308", res)
	}
}

// El RUC configurado en el cliente (SUNAT_RUC) debe ser el mismo del emisor
// del XML (la empresa en la base de datos).
func TestSimulador_RechazaRUCDistintoAlDelUsuario(t *testing.T) {
	_, c := levantar(t, simulador.Config{})
	c.RUC = "20999999999"
	res, err := c.Enviar(context.Background(), "c1", firmar(t, firmador(t), factura(11, "118.00")))
	if err != nil {
		t.Fatalf("Enviar: %v", err)
	}
	if res.Aceptado || res.Codigo != "2305" {
		t.Fatalf("res = %+v; se esperaba rechazo 2305", res)
	}
}

func TestSimulador_ReenvioIdenticoYDuplicado(t *testing.T) {
	_, c := levantar(t, simulador.Config{})
	f := firmador(t)
	original := firmar(t, f, factura(12, "118.00"))

	primero, err := c.Enviar(context.Background(), "c1", original)
	if err != nil || !primero.Aceptado {
		t.Fatalf("primer envío: %+v err=%v", primero, err)
	}
	// Mismo XML: devuelve el mismo CDR (el worker puede reintentar sin miedo).
	segundo, err := c.Enviar(context.Background(), "c1", original)
	if err != nil || !segundo.Aceptado || !bytes.Equal(segundo.CDR, primero.CDR) {
		t.Fatalf("reenvío idéntico: %+v err=%v", segundo, err)
	}
	// Mismo número con otro contenido: excepción 1033.
	otro, err := c.Enviar(context.Background(), "c1", firmar(t, f, factura(12, "236.00")))
	if err != nil {
		t.Fatalf("Enviar: %v", err)
	}
	if otro.Aceptado || !strings.Contains(otro.Mensaje, "1033") {
		t.Fatalf("res = %+v; se esperaba excepción 1033", otro)
	}
}

func TestSimulador_CredencialesIncorrectas(t *testing.T) {
	_, c := levantar(t, simulador.Config{Usuario: "SIMULADOR", Clave: "otra"})
	res, err := c.Enviar(context.Background(), "c1", firmar(t, firmador(t), factura(13, "118.00")))
	if err != nil {
		t.Fatalf("Enviar: %v", err)
	}
	if res.Aceptado || !strings.Contains(res.Mensaje, "0102") {
		t.Fatalf("res = %+v; se esperaba excepción 0102", res)
	}
}

// Una falla inyectada es un error de transporte: el worker reintenta con backoff.
func TestSimulador_FallaInyectadaEsReintentable(t *testing.T) {
	_, c := levantar(t, simulador.Config{TasaFalla: 1})
	_, err := c.Enviar(context.Background(), "c1", firmar(t, firmador(t), factura(14, "118.00")))
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("err = %v; se esperaba HTTP 503", err)
	}
}

func TestSimulador_NombreDeArchivoInvalido(t *testing.T) {
	srv, _ := levantar(t, simulador.Config{})
	var z bytes.Buffer
	zw := zip.NewWriter(&z)
	_, _ = zw.Create("factura.xml")
	_ = zw.Close()
	body := `<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/" xmlns:ser="http://service.sunat.gob.pe" xmlns:wsse="x">` +
		`<soapenv:Header><wsse:Security><wsse:UsernameToken><wsse:Username>20100070970SIMULADOR</wsse:Username><wsse:Password>x</wsse:Password></wsse:UsernameToken></wsse:Security></soapenv:Header>` +
		`<soapenv:Body><ser:sendBill><fileName>factura.zip</fileName><contentFile>` + base64.StdEncoding.EncodeToString(z.Bytes()) + `</contentFile></ser:sendBill></soapenv:Body></soapenv:Envelope>`
	resp, err := http.Post(srv.URL, "text/xml", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusInternalServerError || !strings.Contains(string(out), "Client.0151") {
		t.Fatalf("status=%d body=%s", resp.StatusCode, out)
	}

	// /estado refleja lo atendido.
	est, err := http.Get(srv.URL + "/estado")
	if err != nil {
		t.Fatal(err)
	}
	defer est.Body.Close()
	var e struct {
		Recibidos   int `json:"recibidos"`
		Excepciones int `json:"excepciones"`
	}
	if err := json.NewDecoder(est.Body).Decode(&e); err != nil || e.Recibidos != 1 || e.Excepciones != 1 {
		t.Fatalf("estado = %+v err=%v", e, err)
	}
}
