package ubl_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/ubl"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/beevik/etree"
	"github.com/shopspring/decimal"
)

const (
	rucEmisor   = "20100070970"
	razonEmisor = "Empresa API SAC"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// 2026-10-21 03:30 UTC = 2026-10-20 22:30 en Lima: la fecha debe salir en hora de Perú.
var fechaEmision = time.Date(2026, 10, 21, 3, 30, 0, 0, time.UTC)

func lineaGravada() domain.LineaComprobante {
	return domain.LineaComprobante{
		ProductoID: "prod-1", Codigo: "P001", Descripcion: "Gaseosa 500ml", Unidad: "NIU",
		Cantidad: 1, PrecioUnit: d("118.00"), Afectacion: domain.AfectacionGravado,
		ValorVenta: d("100.00"), IGV: d("18.00"), Total: d("118.00"),
	}
}

func facturaBase() *domain.Comprobante {
	return &domain.Comprobante{
		Tipo: domain.TipoFactura, Serie: "F001", Numero: 7,
		CreadoEn:   fechaEmision,
		Cliente:    &domain.DatosCliente{TipoDoc: "RUC", Numero: "20601234567", RazonSocial: "Cliente & Hijos S.A.C."},
		ValorVenta: d("100.00"), IGV: d("18.00"), Total: d("118.00"),
		Lineas: []domain.LineaComprobante{lineaGravada()},
	}
}

func generar(t *testing.T, c *domain.Comprobante) (*etree.Element, []byte) {
	t.Helper()
	xml, err := ubl.Generar(c, rucEmisor, razonEmisor)
	if err != nil {
		t.Fatalf("Generar: %v", err)
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(xml); err != nil {
		t.Fatalf("XML mal formado: %v\n%s", err, xml)
	}
	return doc.Root(), xml
}

func texto(t *testing.T, root *etree.Element, path string) string {
	t.Helper()
	el := root.FindElement(path)
	if el == nil {
		t.Fatalf("no se encontró %s", path)
	}
	return el.Text()
}

func atributo(t *testing.T, root *etree.Element, path, attr string) string {
	t.Helper()
	el := root.FindElement(path)
	if el == nil {
		t.Fatalf("no se encontró %s", path)
	}
	return el.SelectAttrValue(attr, "")
}

func TestUBL_FacturaCabeceraSUNAT(t *testing.T) {
	root, _ := generar(t, facturaBase())

	if root.Tag != "Invoice" || root.NamespaceURI() != ubl.NsInvoice {
		t.Fatalf("raíz = %s (%s)", root.Tag, root.NamespaceURI())
	}
	checks := map[string]string{
		"./cbc:UBLVersionID":         "2.1",
		"./cbc:CustomizationID":      "2.0",
		"./cbc:ID":                   "F001-7",
		"./cbc:IssueDate":            "2026-10-20",
		"./cbc:IssueTime":            "22:30:00",
		"./cbc:InvoiceTypeCode":      "01",
		"./cbc:DocumentCurrencyCode": "PEN",
	}
	for path, want := range checks {
		if got := texto(t, root, path); got != want {
			t.Errorf("%s = %q, se esperaba %q", path, got, want)
		}
	}
	if got := atributo(t, root, "./cbc:InvoiceTypeCode", "listID"); got != "0101" {
		t.Errorf("InvoiceTypeCode@listID = %q, se esperaba 0101 (venta interna)", got)
	}
	if got := texto(t, root, "./cac:Signature/cac:DigitalSignatureAttachment/cac:ExternalReference/cbc:URI"); got != "#"+ubl.SignatureID {
		t.Errorf("referencia de firma = %q", got)
	}
	if got := texto(t, root, "./cac:PaymentTerms/cbc:PaymentMeansID"); got != "Contado" {
		t.Errorf("forma de pago = %q", got)
	}
}

func TestUBL_PartesConDocumentoDeIdentidad(t *testing.T) {
	root, xml := generar(t, facturaBase())

	emisor := "./cac:AccountingSupplierParty/cac:Party"
	if got := atributo(t, root, emisor+"/cac:PartyIdentification/cbc:ID", "schemeID"); got != "6" {
		t.Errorf("emisor schemeID = %q, se esperaba 6 (RUC)", got)
	}
	if got := texto(t, root, emisor+"/cac:PartyLegalEntity/cbc:RegistrationName"); got != razonEmisor {
		t.Errorf("razón social emisor = %q", got)
	}
	if got := texto(t, root, emisor+"/cac:PartyLegalEntity/cac:RegistrationAddress/cbc:AddressTypeCode"); got != ubl.CodigoEstablecimiento {
		t.Errorf("AddressTypeCode = %q", got)
	}

	cliente := "./cac:AccountingCustomerParty/cac:Party"
	if got := atributo(t, root, cliente+"/cac:PartyIdentification/cbc:ID", "schemeID"); got != "6" {
		t.Errorf("cliente schemeID = %q, se esperaba 6 (RUC)", got)
	}
	if got := texto(t, root, cliente+"/cac:PartyLegalEntity/cbc:RegistrationName"); got != "Cliente & Hijos S.A.C." {
		t.Errorf("razón social cliente = %q", got)
	}
	if !bytes.Contains(xml, []byte("Cliente &amp; Hijos")) {
		t.Errorf("el & del cliente no se escapó")
	}
}

func TestUBL_ImpuestosYTotales(t *testing.T) {
	root, _ := generar(t, facturaBase())

	if got := texto(t, root, "./cac:TaxTotal/cbc:TaxAmount"); got != "18.00" {
		t.Errorf("IGV total = %q", got)
	}
	if got := atributo(t, root, "./cac:TaxTotal/cbc:TaxAmount", "currencyID"); got != "PEN" {
		t.Errorf("currencyID = %q", got)
	}
	sub := "./cac:TaxTotal/cac:TaxSubtotal"
	if got := texto(t, root, sub+"/cbc:TaxableAmount"); got != "100.00" {
		t.Errorf("base imponible = %q", got)
	}
	if got := texto(t, root, sub+"/cac:TaxCategory/cac:TaxScheme/cbc:ID"); got != "1000" {
		t.Errorf("código de tributo = %q, se esperaba 1000 (IGV)", got)
	}
	if got := texto(t, root, sub+"/cac:TaxCategory/cac:TaxScheme/cbc:TaxTypeCode"); got != "VAT" {
		t.Errorf("TaxTypeCode = %q", got)
	}
	totales := map[string]string{
		"./cac:LegalMonetaryTotal/cbc:LineExtensionAmount": "100.00",
		"./cac:LegalMonetaryTotal/cbc:TaxInclusiveAmount":  "118.00",
		"./cac:LegalMonetaryTotal/cbc:PayableAmount":       "118.00",
	}
	for path, want := range totales {
		if got := texto(t, root, path); got != want {
			t.Errorf("%s = %q, se esperaba %q", path, got, want)
		}
	}
}

func TestUBL_LineaCompleta(t *testing.T) {
	root, _ := generar(t, facturaBase())
	l := "./cac:InvoiceLine"

	if got := texto(t, root, l+"/cbc:InvoicedQuantity"); got != "1" {
		t.Errorf("cantidad = %q", got)
	}
	if got := atributo(t, root, l+"/cbc:InvoicedQuantity", "unitCode"); got != "NIU" {
		t.Errorf("unitCode = %q", got)
	}
	checks := map[string]string{
		l + "/cbc:LineExtensionAmount":                                                 "100.00",
		l + "/cac:PricingReference/cac:AlternativeConditionPrice/cbc:PriceAmount":      "118.00",
		l + "/cac:PricingReference/cac:AlternativeConditionPrice/cbc:PriceTypeCode":    "01",
		l + "/cac:TaxTotal/cbc:TaxAmount":                                              "18.00",
		l + "/cac:TaxTotal/cac:TaxSubtotal/cac:TaxCategory/cbc:Percent":                "18.00",
		l + "/cac:TaxTotal/cac:TaxSubtotal/cac:TaxCategory/cbc:TaxExemptionReasonCode": "10",
		l + "/cac:Item/cbc:Description":                                                "Gaseosa 500ml",
		l + "/cac:Item/cac:SellersItemIdentification/cbc:ID":                           "P001",
		l + "/cac:Price/cbc:PriceAmount":                                               "100.00",
	}
	for path, want := range checks {
		if got := texto(t, root, path); got != want {
			t.Errorf("%s = %q, se esperaba %q", path, got, want)
		}
	}
}

// El XSD de UBL 2.1 es una secuencia: un elemento fuera de orden es error de esquema.
func TestUBL_OrdenDeElementosSegunXSD(t *testing.T) {
	root, _ := generar(t, facturaBase())
	want := []string{
		"ext:UBLExtensions", "cbc:UBLVersionID", "cbc:CustomizationID", "cbc:ID",
		"cbc:IssueDate", "cbc:IssueTime", "cbc:InvoiceTypeCode", "cbc:DocumentCurrencyCode",
		"cac:Signature", "cac:AccountingSupplierParty", "cac:AccountingCustomerParty",
		"cac:PaymentTerms", "cac:TaxTotal", "cac:LegalMonetaryTotal", "cac:InvoiceLine",
	}
	var got []string
	for _, c := range root.ChildElements() {
		got = append(got, c.FullTag())
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("orden de la raíz:\n got  %v\n want %v", got, want)
	}

	linea := root.FindElement("./cac:InvoiceLine")
	wantLinea := []string{
		"cbc:ID", "cbc:InvoicedQuantity", "cbc:LineExtensionAmount",
		"cac:PricingReference", "cac:TaxTotal", "cac:Item", "cac:Price",
	}
	got = got[:0]
	for _, c := range linea.ChildElements() {
		got = append(got, c.FullTag())
	}
	if strings.Join(got, ",") != strings.Join(wantLinea, ",") {
		t.Fatalf("orden de InvoiceLine:\n got  %v\n want %v", got, wantLinea)
	}
}

func TestUBL_BoletaSinClienteUsaClientesVarios(t *testing.T) {
	c := facturaBase()
	c.Tipo, c.Serie, c.Numero, c.Cliente = domain.TipoBoleta, "B001", 1, nil
	root, _ := generar(t, c)

	if got := texto(t, root, "./cbc:InvoiceTypeCode"); got != "03" {
		t.Errorf("tipo = %q, se esperaba 03 (boleta)", got)
	}
	cliente := "./cac:AccountingCustomerParty/cac:Party"
	if got := atributo(t, root, cliente+"/cac:PartyIdentification/cbc:ID", "schemeID"); got != "0" {
		t.Errorf("schemeID = %q", got)
	}
	if got := texto(t, root, cliente+"/cac:PartyLegalEntity/cbc:RegistrationName"); got != "CLIENTES VARIOS" {
		t.Errorf("nombre = %q", got)
	}
	if root.FindElement("./cac:PaymentTerms") != nil {
		t.Errorf("la boleta no debe llevar PaymentTerms")
	}
}

func TestUBL_BoletaConDNI(t *testing.T) {
	c := facturaBase()
	c.Tipo, c.Serie = domain.TipoBoleta, "B001"
	c.Cliente = &domain.DatosCliente{TipoDoc: "DNI", Numero: "12345678", RazonSocial: "Ana Pérez"}
	root, _ := generar(t, c)
	if got := atributo(t, root, "./cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification/cbc:ID", "schemeID"); got != "1" {
		t.Errorf("schemeID = %q, se esperaba 1 (DNI)", got)
	}
}

func TestUBL_AfectacionesMixtasAgrupaSubtotales(t *testing.T) {
	c := facturaBase()
	c.Lineas = append(c.Lineas, domain.LineaComprobante{
		Descripcion: "Libro", Cantidad: 2, PrecioUnit: d("25.00"), Afectacion: domain.AfectacionExonerado,
		ValorVenta: d("50.00"), IGV: d("0"), Total: d("50.00"),
	})
	c.ValorVenta, c.Total = d("150.00"), d("168.00")
	root, _ := generar(t, c)

	subs := root.FindElements("./cac:TaxTotal/cac:TaxSubtotal")
	if len(subs) != 2 {
		t.Fatalf("TaxSubtotal = %d, se esperaban 2", len(subs))
	}
	if got := subs[1].FindElement("./cac:TaxCategory/cac:TaxScheme/cbc:ID").Text(); got != "9997" {
		t.Errorf("tributo exonerado = %q, se esperaba 9997", got)
	}
	if got := subs[1].FindElement("./cbc:TaxableAmount").Text(); got != "50.00" {
		t.Errorf("base exonerada = %q", got)
	}

	lineas := root.FindElements("./cac:InvoiceLine")
	cat := lineas[1].FindElement("./cac:TaxTotal/cac:TaxSubtotal/cac:TaxCategory")
	if got := cat.FindElement("./cbc:TaxExemptionReasonCode").Text(); got != "20" {
		t.Errorf("TaxExemptionReasonCode = %q, se esperaba 20", got)
	}
	if got := cat.FindElement("./cbc:Percent").Text(); got != "0.00" {
		t.Errorf("Percent exonerado = %q", got)
	}
	if got := lineas[1].FindElement("./cac:Price/cbc:PriceAmount").Text(); got != "25.00" {
		t.Errorf("valor unitario = %q", got)
	}
}

// Cantidad × valor unitario debe reconstruir el valor de venta: no se trunca a 2 decimales.
func TestUBL_ValorUnitarioConDecimales(t *testing.T) {
	c := facturaBase()
	c.Lineas = []domain.LineaComprobante{{
		Descripcion: "Pan", Cantidad: 7, PrecioUnit: d("10.00"), Afectacion: domain.AfectacionGravado,
		ValorVenta: d("59.32"), IGV: d("10.68"), Total: d("70.00"),
	}}
	c.ValorVenta, c.IGV, c.Total = d("59.32"), d("10.68"), d("70.00")
	root, _ := generar(t, c)
	if got := texto(t, root, "./cac:InvoiceLine/cac:Price/cbc:PriceAmount"); got != "8.4742857143" {
		t.Errorf("valor unitario = %q", got)
	}
	if got := texto(t, root, "./cac:InvoiceLine/cac:PricingReference/cac:AlternativeConditionPrice/cbc:PriceAmount"); got != "10.00" {
		t.Errorf("precio unitario = %q", got)
	}
}

func TestUBL_DescripcionPorDefectoParaLineasAntiguas(t *testing.T) {
	c := facturaBase()
	c.Lineas[0].Descripcion, c.Lineas[0].Codigo, c.Lineas[0].Unidad = "", "", ""
	root, _ := generar(t, c)
	if got := texto(t, root, "./cac:InvoiceLine/cac:Item/cbc:Description"); got != "prod-1" {
		t.Errorf("descripción = %q, se esperaba el id del producto", got)
	}
	if got := atributo(t, root, "./cac:InvoiceLine/cbc:InvoicedQuantity", "unitCode"); got != ubl.UnidadPorDefecto {
		t.Errorf("unitCode = %q", got)
	}
}

func TestUBL_RechazaDatosInvalidos(t *testing.T) {
	casos := map[string]struct {
		mutar func(*domain.Comprobante)
		ruc   string
		razon string
	}{
		"comprobante nil":        {mutar: nil, ruc: rucEmisor, razon: razonEmisor},
		"factura sin RUC":        {mutar: func(c *domain.Comprobante) { c.Cliente = &domain.DatosCliente{TipoDoc: "DNI", Numero: "12345678"} }, ruc: rucEmisor, razon: razonEmisor},
		"factura sin cliente":    {mutar: func(c *domain.Comprobante) { c.Cliente = nil }, ruc: rucEmisor, razon: razonEmisor},
		"RUC emisor vacío":       {mutar: func(*domain.Comprobante) {}, ruc: "", razon: razonEmisor},
		"RUC emisor corto":       {mutar: func(*domain.Comprobante) {}, ruc: "2010007097", razon: razonEmisor},
		"razón social vacía":     {mutar: func(*domain.Comprobante) {}, ruc: rucEmisor, razon: "  "},
		"sin líneas":             {mutar: func(c *domain.Comprobante) { c.Lineas = nil }, ruc: rucEmisor, razon: razonEmisor},
		"afectación desconocida": {mutar: func(c *domain.Comprobante) { c.Lineas[0].Afectacion = "gratuito" }, ruc: rucEmisor, razon: razonEmisor},
		"cantidad cero":          {mutar: func(c *domain.Comprobante) { c.Lineas[0].Cantidad = 0 }, ruc: rucEmisor, razon: razonEmisor},
		"sin fecha":              {mutar: func(c *domain.Comprobante) { c.CreadoEn = time.Time{} }, ruc: rucEmisor, razon: razonEmisor},
		"sin número":             {mutar: func(c *domain.Comprobante) { c.Numero = 0 }, ruc: rucEmisor, razon: razonEmisor},
	}
	for nombre, caso := range casos {
		t.Run(nombre, func(t *testing.T) {
			var c *domain.Comprobante
			if caso.mutar != nil {
				c = facturaBase()
				caso.mutar(c)
			}
			if xml, err := ubl.Generar(c, caso.ruc, caso.razon); err == nil {
				t.Fatalf("se esperaba error, se generó:\n%s", xml)
			}
		})
	}
}
