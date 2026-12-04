package firma_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/firma"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/ubl"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
	"github.com/shopspring/decimal"
	"software.sslmate.com/src/go-pkcs12"
)

func sampleUBL(t *testing.T) []byte {
	t.Helper()
	c := &domain.Comprobante{
		Tipo: domain.TipoFactura, Serie: "F001", Numero: 7,
		CreadoEn:   time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC),
		Cliente:    &domain.DatosCliente{Numero: "20601234567", RazonSocial: "Cliente & Hijos S.A.C."},
		ValorVenta: decimal.RequireFromString("100.00"),
		IGV:        decimal.RequireFromString("18.00"),
		Total:      decimal.RequireFromString("118.00"),
		Lineas: []domain.LineaComprobante{{
			Descripcion: "Producto de prueba", Unidad: "NIU",
			Cantidad: 1, PrecioUnit: decimal.RequireFromString("118.00"),
			Afectacion: domain.AfectacionGravado,
			ValorVenta: decimal.RequireFromString("100.00"),
			IGV:        decimal.RequireFromString("18.00"), Total: decimal.RequireFromString("118.00"),
		}},
	}
	xml, err := ubl.Generar(c, "20100070970", "Empresa API SAC")
	if err != nil {
		t.Fatal(err)
	}
	return xml
}

func signSample(t *testing.T) (signed []byte, certDER []byte) {
	t.Helper()
	path, pass := writeTestPFX(t)
	signer, err := firma.NewPKCS12FromFile(path, pass)
	if err != nil {
		t.Fatal(err)
	}
	out, err := signer.FirmarXML(context.Background(), sampleUBL(t))
	if err != nil {
		t.Fatalf("FirmarXML: %v", err)
	}
	raw, _ := os.ReadFile(path)
	_, cert, err := pkcs12.Decode(raw, pass)
	if err != nil {
		t.Fatal(err)
	}
	return out, cert.Raw
}

func validate(t *testing.T, xml, certDER []byte) error {
	t.Helper()
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(xml); err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(certDER)
	vctx := dsig.NewDefaultValidationContext(&dsig.MemoryX509CertificateStore{Roots: []*x509.Certificate{cert}})
	vctx.Clock = dsig.NewFakeClockAt(time.Now())
	_, err := vctx.Validate(doc.Root())
	return err
}

func TestPKCS12_FirmaEnExtensionContent(t *testing.T) {
	out, _ := signSample(t)
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(out); err != nil {
		t.Fatal(err)
	}
	root := doc.Root()
	for _, c := range root.ChildElements() {
		if c.Tag == "Signature" && c.NamespaceURI() == dsig.Namespace {
			t.Fatal("ds:Signature no debe estar como hijo directo de la raíz")
		}
	}
	first := root.ChildElements()[0]
	if first.Tag != "UBLExtensions" {
		t.Fatalf("primer hijo = %s, se esperaba UBLExtensions", first.Tag)
	}
	sig := root.FindElement("./ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent/ds:Signature")
	if sig == nil {
		t.Fatalf("ds:Signature no encontrado en ExtensionContent:\n%s", out)
	}
	if id := sig.SelectAttrValue("Id", ""); id != ubl.SignatureID {
		t.Fatalf("Signature Id = %q", id)
	}
	if ref := sig.FindElement("./ds:SignedInfo/ds:Reference"); ref == nil || ref.SelectAttrValue("URI", "x") != "" {
		t.Fatal("Reference URI debe ser \"\"")
	}
	if m := sig.FindElement("./ds:SignedInfo/ds:SignatureMethod"); m.SelectAttrValue("Algorithm", "") != dsig.RSASHA256SignatureMethod {
		t.Fatalf("SignatureMethod = %s", m.SelectAttrValue("Algorithm", ""))
	}
	if sig.FindElement("./ds:KeyInfo/ds:X509Data/ds:X509Certificate") == nil {
		t.Fatal("falta X509Certificate en KeyInfo")
	}
	if !strings.HasPrefix(string(out), "<?xml") {
		t.Fatal("se perdió la declaración XML")
	}
}

func TestPKCS12_FirmaVerificable(t *testing.T) {
	out, cert := signSample(t)
	if err := validate(t, out, cert); err != nil {
		t.Fatalf("firma no valida: %v\n%s", err, out)
	}
}

func TestPKCS12_FirmaDetectaManipulacion(t *testing.T) {
	out, cert := signSample(t)
	tampered := []byte(strings.Replace(string(out), "118.00", "1.00", 1))
	if err := validate(t, tampered, cert); err == nil {
		t.Fatal("se esperaba error al validar XML manipulado")
	}
}

func TestPKCS12_CreaUBLExtensionsSiFalta(t *testing.T) {
	path, pass := writeTestPFX(t)
	signer, _ := firma.NewPKCS12FromFile(path, pass)
	xml := []byte(`<?xml version="1.0" encoding="UTF-8"?><Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"><x/></Invoice>`)
	out, err := signer.FirmarXML(context.Background(), xml)
	if err != nil {
		t.Fatal(err)
	}
	doc := etree.NewDocument()
	_ = doc.ReadFromBytes(out)
	if doc.Root().FindElement("./ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent/ds:Signature") == nil {
		t.Fatalf("no se creó el contenedor:\n%s", out)
	}
	raw, _ := os.ReadFile(path)
	_, cert, _ := pkcs12.Decode(raw, pass)
	if err := validate(t, out, cert.Raw); err != nil {
		t.Fatalf("firma no valida: %v", err)
	}
}

func TestPKCS12_RechazaDobleFirma(t *testing.T) {
	path, pass := writeTestPFX(t)
	signer, _ := firma.NewPKCS12FromFile(path, pass)
	once, err := signer.FirmarXML(context.Background(), sampleUBL(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := signer.FirmarXML(context.Background(), once); err == nil {
		t.Fatal("se esperaba error al firmar dos veces")
	}
}

func TestPKCS12_FirmarXML_Enveloped(t *testing.T) {
	path, pass := writeTestPFX(t)
	signer, err := firma.NewPKCS12FromFile(path, pass)
	if err != nil {
		t.Fatalf("NewPKCS12FromFile: %v", err)
	}
	xml := []byte(`<?xml version="1.0" encoding="UTF-8"?><Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"><cbc:ID xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">F001-1</cbc:ID></Invoice>`)
	out, err := signer.FirmarXML(context.Background(), xml)
	if err != nil {
		t.Fatalf("FirmarXML: %v", err)
	}
	s := string(out)
	if !strings.Contains(s, "Signature") {
		t.Fatalf("expected Signature element, got %s", s[:min(200, len(s))])
	}
	if strings.HasPrefix(s, "SIGNED:") {
		t.Fatal("should not keep fake prefix")
	}
}

func TestPKCS12_StripsFakePrefix(t *testing.T) {
	path, pass := writeTestPFX(t)
	signer, err := firma.NewPKCS12FromFile(path, pass)
	if err != nil {
		t.Fatal(err)
	}
	xml := []byte(`SIGNED:<?xml version="1.0"?><Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"><x/></Invoice>`)
	out, err := signer.FirmarXML(context.Background(), xml)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(string(out), "SIGNED:") {
		t.Fatal("fake prefix not stripped")
	}
}

func TestNewFromPaths_FakeWhenEmpty(t *testing.T) {
	p, mode, err := firma.NewFromPaths("", "")
	if err != nil || mode != "fake" {
		t.Fatalf("mode=%q err=%v", mode, err)
	}
	out, err := p.FirmarXML(context.Background(), []byte("<a/>"))
	if err != nil || !strings.HasPrefix(string(out), "SIGNED:") {
		t.Fatalf("fake behavior broken: %q err=%v", out, err)
	}
}

func writeTestPFX(t *testing.T) (path, password string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test-emisor"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	password = "testpass"
	pfx, err := pkcs12.Legacy.Encode(key, cert, nil, password)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path = filepath.Join(dir, "test.pfx")
	if err := os.WriteFile(path, pfx, 0o600); err != nil {
		t.Fatal(err)
	}
	return path, password
}
