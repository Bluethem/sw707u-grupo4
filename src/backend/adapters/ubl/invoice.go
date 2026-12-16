package ubl

import (
	"bytes"
	"fmt"
	"html"
	"strings"
	"time"
	"unicode"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/shopspring/decimal"
)

const (
	NsInvoice = "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
	NsCAC     = "urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
	NsCBC     = "urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"
	NsExt     = "urn:oasis:names:specification:ubl:schema:xsd:CommonExtensionComponents-2"

	// SignatureID es el Id del <ds:Signature>; cac:Signature lo referencia como "#SignatureSP".
	SignatureID = "SignatureSP"

	// Moneda de todos los importes (catálogo ISO 4217). Solo soles por ahora.
	Moneda = "PEN"
	// TipoOperacionVentaInterna es el listID de InvoiceTypeCode (catálogo 51).
	TipoOperacionVentaInterna = "0101"
	// CodigoEstablecimiento es el código de domicilio fiscal/anexo del emisor
	// registrado en SUNAT ("0000" = domicilio fiscal).
	CodigoEstablecimiento = "0000"
	// UnidadPorDefecto (catálogo 03, UN/ECE rec 20): "NIU" = unidad (bienes).
	UnidadPorDefecto = "NIU"

	// Cliente sin documento (boletas por debajo del umbral de identificación).
	clienteVariosScheme = "0"
	clienteVariosNumero = "00000000"
	clienteVariosNombre = "CLIENTES VARIOS"

	maxDescripcion = 500
)

// zonaPeru: SUNAT valida IssueDate/IssueTime en hora local de Perú (UTC-5,
// sin horario de verano). Se usa FixedZone para no depender de tzdata, que la
// imagen alpine del contenedor no incluye.
var zonaPeru = time.FixedZone("PET", -5*60*60)

// tributo agrupa los códigos SUNAT de una afectación del IGV.
type tributo struct {
	Codigo    string // catálogo 05: 1000 IGV, 9997 EXO, 9998 INA
	Nombre    string // catálogo 05: IGV, EXO, INA
	TipoUNECE string // catálogo 05: VAT o FRE
	Categoria string // UN/ECE 5305: S (estándar), E (exonerado), O (fuera de alcance)
	Exencion  string // catálogo 07: 10, 20, 30
}

// tributos es la tabla de afectaciones soportadas. Una afectación que no esté
// aquí se rechaza antes de generar el XML.
var tributos = map[domain.Afectacion]tributo{
	domain.AfectacionGravado:   {Codigo: "1000", Nombre: "IGV", TipoUNECE: "VAT", Categoria: "S", Exencion: "10"},
	domain.AfectacionExonerado: {Codigo: "9997", Nombre: "EXO", TipoUNECE: "VAT", Categoria: "E", Exencion: "20"},
	domain.AfectacionInafecto:  {Codigo: "9998", Nombre: "INA", TipoUNECE: "FRE", Categoria: "O", Exencion: "30"},
}

// ordenTributos fija el orden de los TaxSubtotal del documento (salida determinista).
var ordenTributos = []domain.Afectacion{
	domain.AfectacionGravado,
	domain.AfectacionExonerado,
	domain.AfectacionInafecto,
}

// esquemasDocumento mapea el tipo de documento del cliente al catálogo 06.
var esquemasDocumento = map[string]string{
	"RUC":       "6",
	"DNI":       "1",
	"CE":        "4",
	"PAS":       "7",
	"PASAPORTE": "7",
}

// Generar construye el XML UBL 2.1 (Invoice, CustomizationID 2.0) de una
// factura (01) o boleta (03) en el formato que valida SUNAT.
//
// Todos los namespaces se declaran en la raíz: la firma usa C14N inclusivo y
// el SignedInfo canónico depende de los namespaces visibles donde se inserta
// (ext:ExtensionContent). El bloque ext:UBLExtensions va vacío y el adaptador
// de firma coloca ahí el <ds:Signature>, como exige SUNAT.
//
// El orden de los elementos sigue el XSD de UBL 2.1: un elemento fuera de
// orden hace que SUNAT rechace el comprobante por error de esquema.
//
// Precondiciones: comprobante con serie, número, fecha, al menos una línea y
// afectaciones conocidas; RUC (11 dígitos) y razón social del emisor; una
// factura exige cliente con RUC.
func Generar(c *domain.Comprobante, emisorRUC, emisorRazon string) ([]byte, error) {
	if err := validar(c, emisorRUC, emisorRazon); err != nil {
		return nil, err
	}
	if c.Tipo == domain.TipoNotaCredito {
		return generarNotaCredito(c, emisorRUC, emisorRazon)
	}
	cliScheme, cliNumero, cliNombre := datosCliente(c.Cliente)
	if c.Tipo == domain.TipoFactura && cliScheme != "6" {
		return nil, fmt.Errorf("ubl: una factura requiere cliente con RUC")
	}

	typeCode := "03"
	if c.Tipo == domain.TipoFactura {
		typeCode = "01"
	}
	emision := c.CreadoEn.In(zonaPeru)

	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	fmt.Fprintf(&b, `<Invoice xmlns="%s" xmlns:cac="%s" xmlns:cbc="%s" xmlns:ext="%s">`, NsInvoice, NsCAC, NsCBC, NsExt)
	b.WriteString(`<ext:UBLExtensions><ext:UBLExtension><ext:ExtensionContent></ext:ExtensionContent></ext:UBLExtension></ext:UBLExtensions>`)
	b.WriteString(`<cbc:UBLVersionID>2.1</cbc:UBLVersionID>`)
	b.WriteString(`<cbc:CustomizationID>2.0</cbc:CustomizationID>`)
	fmt.Fprintf(&b, `<cbc:ID>%s-%d</cbc:ID>`, esc(c.Serie), c.Numero)
	fmt.Fprintf(&b, `<cbc:IssueDate>%s</cbc:IssueDate>`, emision.Format("2006-01-02"))
	fmt.Fprintf(&b, `<cbc:IssueTime>%s</cbc:IssueTime>`, emision.Format("15:04:05"))
	fmt.Fprintf(&b, `<cbc:InvoiceTypeCode listID="%s" listAgencyName="PE:SUNAT" listName="Tipo de Documento" listURI="urn:pe:gob:sunat:cpe:see:gem:catalogos:catalogo01">%s</cbc:InvoiceTypeCode>`,
		TipoOperacionVentaInterna, typeCode)
	fmt.Fprintf(&b, `<cbc:DocumentCurrencyCode listID="ISO 4217 Alpha" listName="Currency" listAgencyName="United Nations Economic Commission for Europe">%s</cbc:DocumentCurrencyCode>`, Moneda)

	writeFirmaYPartes(&b, emisorRUC, emisorRazon, cliScheme, cliNumero, cliNombre)

	// Forma de pago: obligatoria en facturas. Solo se emite al contado.
	if c.Tipo == domain.TipoFactura {
		b.WriteString(`<cac:PaymentTerms><cbc:ID>FormaPago</cbc:ID><cbc:PaymentMeansID>Contado</cbc:PaymentMeansID></cac:PaymentTerms>`)
	}

	writeTaxTotal(&b, c)

	// Totales monetarios (en el XSD va antes de InvoiceLine).
	b.WriteString(`<cac:LegalMonetaryTotal>`)
	fmt.Fprintf(&b, `<cbc:LineExtensionAmount currencyID="%s">%s</cbc:LineExtensionAmount>`, Moneda, dec(c.ValorVenta))
	fmt.Fprintf(&b, `<cbc:TaxInclusiveAmount currencyID="%s">%s</cbc:TaxInclusiveAmount>`, Moneda, dec(c.Total))
	fmt.Fprintf(&b, `<cbc:PayableAmount currencyID="%s">%s</cbc:PayableAmount>`, Moneda, dec(c.Total))
	b.WriteString(`</cac:LegalMonetaryTotal>`)

	for i, l := range c.Lineas {
		writeLinea(&b, i+1, l, "InvoiceLine", "InvoicedQuantity")
	}

	b.WriteString(`</Invoice>`)
	return b.Bytes(), nil
}

func writeFirmaYPartes(b *bytes.Buffer, emisorRUC, emisorRazon, cliScheme, cliNumero, cliNombre string) {
	// Referencia a la firma digital (obligatoria para SUNAT).
	b.WriteString(`<cac:Signature>`)
	fmt.Fprintf(b, `<cbc:ID>%s</cbc:ID>`, esc(emisorRUC))
	b.WriteString(`<cac:SignatoryParty><cac:PartyIdentification>`)
	fmt.Fprintf(b, `<cbc:ID>%s</cbc:ID>`, esc(emisorRUC))
	b.WriteString(`</cac:PartyIdentification><cac:PartyName>`)
	fmt.Fprintf(b, `<cbc:Name>%s</cbc:Name>`, esc(emisorRazon))
	b.WriteString(`</cac:PartyName></cac:SignatoryParty>`)
	b.WriteString(`<cac:DigitalSignatureAttachment><cac:ExternalReference>`)
	fmt.Fprintf(b, `<cbc:URI>#%s</cbc:URI>`, SignatureID)
	b.WriteString(`</cac:ExternalReference></cac:DigitalSignatureAttachment></cac:Signature>`)

	// Emisor.
	b.WriteString(`<cac:AccountingSupplierParty><cac:Party><cac:PartyIdentification>`)
	writeDocumentoIdentidad(b, "6", emisorRUC)
	b.WriteString(`</cac:PartyIdentification><cac:PartyName>`)
	fmt.Fprintf(b, `<cbc:Name>%s</cbc:Name>`, esc(emisorRazon))
	b.WriteString(`</cac:PartyName><cac:PartyLegalEntity>`)
	fmt.Fprintf(b, `<cbc:RegistrationName>%s</cbc:RegistrationName>`, esc(emisorRazon))
	b.WriteString(`<cac:RegistrationAddress>`)
	fmt.Fprintf(b, `<cbc:AddressTypeCode listAgencyName="PE:SUNAT" listName="Establecimientos anexos">%s</cbc:AddressTypeCode>`, CodigoEstablecimiento)
	b.WriteString(`</cac:RegistrationAddress>`)
	b.WriteString(`</cac:PartyLegalEntity></cac:Party></cac:AccountingSupplierParty>`)

	// Adquirente (siempre presente; "clientes varios" si la boleta no lo identifica).
	b.WriteString(`<cac:AccountingCustomerParty><cac:Party><cac:PartyIdentification>`)
	writeDocumentoIdentidad(b, cliScheme, cliNumero)
	b.WriteString(`</cac:PartyIdentification><cac:PartyLegalEntity>`)
	fmt.Fprintf(b, `<cbc:RegistrationName>%s</cbc:RegistrationName>`, esc(cliNombre))
	b.WriteString(`</cac:PartyLegalEntity></cac:Party></cac:AccountingCustomerParty>`)

}

func writeTaxTotal(b *bytes.Buffer, c *domain.Comprobante) {
	// Totales de impuestos del documento, agrupados por afectación.
	type subtotal struct{ base, impuesto decimal.Decimal }
	porAfectacion := map[domain.Afectacion]*subtotal{}
	for _, l := range c.Lineas {
		s := porAfectacion[l.Afectacion]
		if s == nil {
			s = &subtotal{}
			porAfectacion[l.Afectacion] = s
		}
		s.base = s.base.Add(l.ValorVenta)
		s.impuesto = s.impuesto.Add(l.IGV)
	}
	b.WriteString(`<cac:TaxTotal>`)
	fmt.Fprintf(b, `<cbc:TaxAmount currencyID="%s">%s</cbc:TaxAmount>`, Moneda, dec(c.IGV))
	for _, af := range ordenTributos {
		s := porAfectacion[af]
		if s == nil {
			continue
		}
		t := tributos[af]
		b.WriteString(`<cac:TaxSubtotal>`)
		fmt.Fprintf(b, `<cbc:TaxableAmount currencyID="%s">%s</cbc:TaxableAmount>`, Moneda, dec(s.base))
		fmt.Fprintf(b, `<cbc:TaxAmount currencyID="%s">%s</cbc:TaxAmount>`, Moneda, dec(s.impuesto))
		b.WriteString(`<cac:TaxCategory>`)
		fmt.Fprintf(b, `<cbc:ID schemeID="UN/ECE 5305" schemeName="Tax Category Identifier" schemeAgencyName="United Nations Economic Commission for Europe">%s</cbc:ID>`, t.Categoria)
		writeTaxScheme(b, t)
		b.WriteString(`</cac:TaxCategory></cac:TaxSubtotal>`)
	}
	b.WriteString(`</cac:TaxTotal>`)

}

// writeLinea escribe un cac:InvoiceLine en el orden del XSD:
// ID, InvoicedQuantity, LineExtensionAmount, PricingReference, TaxTotal, Item, Price.
func writeLinea(b *bytes.Buffer, n int, l domain.LineaComprobante, elemento, elementoCantidad string) {
	t := tributos[l.Afectacion]
	cantidad := decimal.NewFromInt(l.Cantidad)
	unidad := strings.ToUpper(strings.TrimSpace(l.Unidad))
	if unidad == "" {
		unidad = UnidadPorDefecto
	}

	// Valor unitario sin impuestos y precio unitario con impuestos. SUNAT
	// acepta hasta 10 decimales y verifica Cantidad × ValorUnitario ≈ LineExtensionAmount,
	// por eso no se redondea a 2 decimales.
	valorUnitario := l.ValorVenta.Div(cantidad)
	precioUnitario := l.PrecioUnit
	if !precioUnitario.GreaterThan(decimal.Zero) {
		precioUnitario = l.Total.Div(cantidad)
	}
	porcentaje := decimal.Zero
	if l.Afectacion == domain.AfectacionGravado {
		porcentaje = domain.TasaIGV.Mul(decimal.NewFromInt(100))
	}

	fmt.Fprintf(b, `<cac:%s>`, elemento)
	fmt.Fprintf(b, `<cbc:ID>%d</cbc:ID>`, n)
	fmt.Fprintf(b, `<cbc:%s unitCode="%s" unitCodeListID="UN/ECE rec 20" unitCodeListAgencyName="United Nations Economic Commission for Europe">%d</cbc:%s>`,
		elementoCantidad, esc(unidad), l.Cantidad, elementoCantidad)
	fmt.Fprintf(b, `<cbc:LineExtensionAmount currencyID="%s">%s</cbc:LineExtensionAmount>`, Moneda, dec(l.ValorVenta))

	b.WriteString(`<cac:PricingReference><cac:AlternativeConditionPrice>`)
	fmt.Fprintf(b, `<cbc:PriceAmount currencyID="%s">%s</cbc:PriceAmount>`, Moneda, precio(precioUnitario))
	b.WriteString(`<cbc:PriceTypeCode listName="Tipo de Precio" listAgencyName="PE:SUNAT" listURI="urn:pe:gob:sunat:cpe:see:gem:catalogos:catalogo16">01</cbc:PriceTypeCode>`)
	b.WriteString(`</cac:AlternativeConditionPrice></cac:PricingReference>`)

	b.WriteString(`<cac:TaxTotal>`)
	fmt.Fprintf(b, `<cbc:TaxAmount currencyID="%s">%s</cbc:TaxAmount>`, Moneda, dec(l.IGV))
	b.WriteString(`<cac:TaxSubtotal>`)
	fmt.Fprintf(b, `<cbc:TaxableAmount currencyID="%s">%s</cbc:TaxableAmount>`, Moneda, dec(l.ValorVenta))
	fmt.Fprintf(b, `<cbc:TaxAmount currencyID="%s">%s</cbc:TaxAmount>`, Moneda, dec(l.IGV))
	b.WriteString(`<cac:TaxCategory>`)
	fmt.Fprintf(b, `<cbc:ID schemeID="UN/ECE 5305" schemeName="Tax Category Identifier" schemeAgencyName="United Nations Economic Commission for Europe">%s</cbc:ID>`, t.Categoria)
	fmt.Fprintf(b, `<cbc:Percent>%s</cbc:Percent>`, dec(porcentaje))
	fmt.Fprintf(b, `<cbc:TaxExemptionReasonCode listAgencyName="PE:SUNAT" listName="Afectacion del IGV" listURI="urn:pe:gob:sunat:cpe:see:gem:catalogos:catalogo07">%s</cbc:TaxExemptionReasonCode>`, t.Exencion)
	writeTaxScheme(b, t)
	b.WriteString(`</cac:TaxCategory></cac:TaxSubtotal></cac:TaxTotal>`)

	b.WriteString(`<cac:Item>`)
	fmt.Fprintf(b, `<cbc:Description>%s</cbc:Description>`, esc(descripcionLinea(l)))
	if codigo := strings.TrimSpace(l.Codigo); codigo != "" {
		fmt.Fprintf(b, `<cac:SellersItemIdentification><cbc:ID>%s</cbc:ID></cac:SellersItemIdentification>`, esc(codigo))
	}
	b.WriteString(`</cac:Item>`)

	b.WriteString(`<cac:Price>`)
	fmt.Fprintf(b, `<cbc:PriceAmount currencyID="%s">%s</cbc:PriceAmount>`, Moneda, precio(valorUnitario))
	b.WriteString(`</cac:Price>`)
	fmt.Fprintf(b, `</cac:%s>`, elemento)
}

func writeTaxScheme(b *bytes.Buffer, t tributo) {
	b.WriteString(`<cac:TaxScheme>`)
	fmt.Fprintf(b, `<cbc:ID schemeID="UN/ECE 5153" schemeName="Codigo de tributos" schemeAgencyName="PE:SUNAT">%s</cbc:ID>`, t.Codigo)
	fmt.Fprintf(b, `<cbc:Name>%s</cbc:Name>`, t.Nombre)
	fmt.Fprintf(b, `<cbc:TaxTypeCode>%s</cbc:TaxTypeCode>`, t.TipoUNECE)
	b.WriteString(`</cac:TaxScheme>`)
}

func writeDocumentoIdentidad(b *bytes.Buffer, scheme, numero string) {
	fmt.Fprintf(b, `<cbc:ID schemeID="%s" schemeName="Documento de Identidad" schemeAgencyName="PE:SUNAT" schemeURI="urn:pe:gob:sunat:cpe:see:gem:catalogos:catalogo06">%s</cbc:ID>`,
		esc(scheme), esc(numero))
}

// validar comprueba las precondiciones de Generar.
func validar(c *domain.Comprobante, emisorRUC, emisorRazon string) error {
	if c == nil {
		return fmt.Errorf("ubl: comprobante nil")
	}
	if c.Tipo != domain.TipoFactura && c.Tipo != domain.TipoBoleta && c.Tipo != domain.TipoNotaCredito {
		return fmt.Errorf("ubl: tipo de comprobante invalido %q", c.Tipo)
	}
	if strings.TrimSpace(c.Serie) == "" || c.Numero <= 0 {
		return fmt.Errorf("ubl: serie/numero requeridos")
	}
	if c.CreadoEn.IsZero() {
		return fmt.Errorf("ubl: fecha de emision requerida")
	}
	ruc := strings.TrimSpace(emisorRUC)
	if len(ruc) != 11 || !soloDigitos(ruc) {
		return fmt.Errorf("ubl: RUC del emisor invalido %q", emisorRUC)
	}
	if strings.TrimSpace(emisorRazon) == "" {
		return fmt.Errorf("ubl: razon social del emisor requerida")
	}
	if len(c.Lineas) == 0 {
		return fmt.Errorf("ubl: comprobante sin lineas")
	}
	for i, l := range c.Lineas {
		if _, ok := tributos[l.Afectacion]; !ok {
			return fmt.Errorf("ubl: linea %d: afectacion desconocida %q", i+1, l.Afectacion)
		}
		if l.Cantidad <= 0 {
			return fmt.Errorf("ubl: linea %d: cantidad debe ser > 0", i+1)
		}
	}
	return nil
}

// datosCliente devuelve (schemeID catálogo 06, número, nombre) del adquirente.
// Si el tipo de documento no viene, se infiere por longitud (11 = RUC, 8 = DNI).
func datosCliente(cl *domain.DatosCliente) (scheme, numero, nombre string) {
	if cl == nil || strings.TrimSpace(cl.Numero) == "" {
		return clienteVariosScheme, clienteVariosNumero, clienteVariosNombre
	}
	numero = strings.TrimSpace(cl.Numero)
	nombre = strings.TrimSpace(cl.RazonSocial)
	if nombre == "" {
		nombre = clienteVariosNombre
	}
	if s, ok := esquemasDocumento[strings.ToUpper(strings.TrimSpace(cl.TipoDoc))]; ok {
		return s, numero, nombre
	}
	switch {
	case len(numero) == 11 && soloDigitos(numero):
		return "6", numero, nombre
	case len(numero) == 8 && soloDigitos(numero):
		return "1", numero, nombre
	default:
		return clienteVariosScheme, numero, nombre
	}
}

// descripcionLinea usa la descripción guardada al emitir; si la línea es
// anterior a ese cambio, recurre al código o al id del producto.
func descripcionLinea(l domain.LineaComprobante) string {
	d := strings.TrimSpace(l.Descripcion)
	if d == "" {
		d = strings.TrimSpace(l.Codigo)
	}
	if d == "" {
		d = strings.TrimSpace(l.ProductoID)
	}
	if d == "" {
		d = "ITEM"
	}
	if r := []rune(d); len(r) > maxDescripcion {
		d = string(r[:maxDescripcion])
	}
	return d
}

// dec formatea importes con 2 decimales.
func dec(d decimal.Decimal) string {
	return d.StringFixed(2)
}

// precio formatea precios unitarios con hasta 10 decimales (mínimo 2).
func precio(d decimal.Decimal) string {
	s := d.Round(10).StringFixed(10)
	s = strings.TrimRight(s, "0")
	if i := strings.IndexByte(s, '.'); i >= 0 && len(s)-i-1 < 2 {
		s += strings.Repeat("0", 2-(len(s)-i-1))
	}
	return s
}

func esc(s string) string {
	return html.EscapeString(strings.TrimSpace(s))
}

func soloDigitos(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
