package ubl

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/shopspring/decimal"
)

// Esquemas SUNAT para documentos que se envían con sendSummary (respuesta
// asíncrona con ticket): resumen diario de boletas (RC) y comunicación de
// baja de facturas (RA).
const (
	NsSummary = "urn:sunat:names:specification:ubl:peru:schema:xsd:SummaryDocuments-1"
	NsVoided  = "urn:sunat:names:specification:ubl:peru:schema:xsd:VoidedDocuments-1"
	NsSAC     = "urn:sunat:names:specification:ubl:peru:schema:xsd:SunatAggregateComponents-1"
)

// Códigos de catálogo 19 (estado del ítem en el resumen diario).
const (
	CondicionAdicionar = "1"
	CondicionAnular    = "3"
)

// FechaPeru devuelve el día calendario de t en hora de Perú, como medianoche
// UTC (la forma en que llegan las columnas DATE). Las funciones de este
// archivo reciben fechas calendario y no las vuelven a convertir de zona.
func FechaPeru(t time.Time) time.Time {
	p := t.In(zonaPeru)
	return time.Date(p.Year(), p.Month(), p.Day(), 0, 0, 0, 0, time.UTC)
}

// IDResumen arma el identificador RC-AAAAMMDD-n / RA-AAAAMMDD-n. La fecha es
// la de generación (no la de emisión de los comprobantes) y el correlativo es
// único por emisor, tipo y día de generación.
func IDResumen(prefijo string, generado time.Time, correlativo int) string {
	return fmt.Sprintf("%s-%s-%d", prefijo, generado.Format("20060102"), correlativo)
}

// LineaResumen es una boleta informada en el resumen diario.
type LineaResumen struct {
	Comprobante *domain.Comprobante
	// Anular informa la boleta con condición 3 (anulación) en vez de 1.
	Anular bool
}

// GenerarResumen construye el XML SummaryDocuments (CustomizationID 1.1) sin
// firmar. referencia (emisión de las boletas) y generado (día en que se arma
// el resumen) son fechas calendario; ver FechaPeru.
func GenerarResumen(id string, referencia, generado time.Time, emisorRUC, emisorRazon string, lineas []LineaResumen) ([]byte, error) {
	if err := validarEmisor(emisorRUC, emisorRazon); err != nil {
		return nil, err
	}
	if len(lineas) == 0 {
		return nil, fmt.Errorf("ubl: resumen sin boletas")
	}
	if len(lineas) > 500 {
		return nil, fmt.Errorf("ubl: un resumen admite hasta 500 boletas (tiene %d)", len(lineas))
	}
	ref := referencia.Format("2006-01-02")

	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	fmt.Fprintf(&b, `<SummaryDocuments xmlns="%s" xmlns:cac="%s" xmlns:cbc="%s" xmlns:ext="%s" xmlns:sac="%s">`,
		NsSummary, NsCAC, NsCBC, NsExt, NsSAC)
	writeCabeceraResumen(&b, id, "1.1", ref, generado, emisorRUC, emisorRazon)

	for i, l := range lineas {
		c := l.Comprobante
		if c == nil {
			return nil, fmt.Errorf("ubl: línea %d del resumen sin comprobante", i+1)
		}
		if c.Tipo != domain.TipoBoleta {
			return nil, fmt.Errorf("ubl: %s-%d no es boleta; las facturas no van en el resumen diario", c.Serie, c.Numero)
		}
		if got := c.CreadoEn.In(zonaPeru).Format("2006-01-02"); got != ref {
			return nil, fmt.Errorf("ubl: %s-%d es del %s y el resumen es del %s", c.Serie, c.Numero, got, ref)
		}
		writeLineaResumen(&b, i+1, l)
	}
	b.WriteString(`</SummaryDocuments>`)
	return b.Bytes(), nil
}

func writeLineaResumen(b *bytes.Buffer, n int, l LineaResumen) {
	c := l.Comprobante
	b.WriteString(`<sac:SummaryDocumentsLine>`)
	fmt.Fprintf(b, `<cbc:LineID>%d</cbc:LineID>`, n)
	b.WriteString(`<cbc:DocumentTypeCode>03</cbc:DocumentTypeCode>`)
	fmt.Fprintf(b, `<cbc:ID>%s-%d</cbc:ID>`, esc(c.Serie), c.Numero)

	// El adquirente solo es obligatorio sobre el umbral de boleta sin
	// documento; si la boleta lo tiene, se informa igual.
	if scheme, numero, _ := datosCliente(c.Cliente); scheme != clienteVariosScheme {
		b.WriteString(`<cac:AccountingCustomerParty>`)
		fmt.Fprintf(b, `<cbc:CustomerAssignedAccountID>%s</cbc:CustomerAssignedAccountID>`, esc(numero))
		fmt.Fprintf(b, `<cbc:AdditionalAccountID>%s</cbc:AdditionalAccountID>`, esc(scheme))
		b.WriteString(`</cac:AccountingCustomerParty>`)
	}

	condicion := CondicionAdicionar
	if l.Anular {
		condicion = CondicionAnular
	}
	fmt.Fprintf(b, `<cac:Status><cbc:ConditionCode>%s</cbc:ConditionCode></cac:Status>`, condicion)
	fmt.Fprintf(b, `<sac:TotalAmount currencyID="%s">%s</sac:TotalAmount>`, Moneda, dec(c.Total))

	// Catálogo 11: 01 gravado, 02 exonerado, 03 inafecto.
	gravado, exonerado, inafecto := totalesPorAfectacion(c)
	writePago := func(monto decimal.Decimal, codigo string) {
		fmt.Fprintf(b, `<sac:BillingPayment><cbc:PaidAmount currencyID="%s">%s</cbc:PaidAmount><cbc:InstructionID>%s</cbc:InstructionID></sac:BillingPayment>`,
			Moneda, dec(monto), codigo)
	}
	writePago(gravado, "01")
	if exonerado.IsPositive() {
		writePago(exonerado, "02")
	}
	if inafecto.IsPositive() {
		writePago(inafecto, "03")
	}

	fmt.Fprintf(b, `<cac:TaxTotal><cbc:TaxAmount currencyID="%s">%s</cbc:TaxAmount>`, Moneda, dec(c.IGV))
	fmt.Fprintf(b, `<cac:TaxSubtotal><cbc:TaxAmount currencyID="%s">%s</cbc:TaxAmount>`, Moneda, dec(c.IGV))
	// SUNAT exige la tasa del tributo en cada línea (error 2992 sin ella).
	b.WriteString(`<cac:TaxCategory><cbc:Percent>18.00</cbc:Percent><cac:TaxScheme><cbc:ID>1000</cbc:ID><cbc:Name>IGV</cbc:Name><cbc:TaxTypeCode>VAT</cbc:TaxTypeCode></cac:TaxScheme></cac:TaxCategory>`)
	b.WriteString(`</cac:TaxSubtotal></cac:TaxTotal>`)
	b.WriteString(`</sac:SummaryDocumentsLine>`)
}

func totalesPorAfectacion(c *domain.Comprobante) (gravado, exonerado, inafecto decimal.Decimal) {
	for _, l := range c.Lineas {
		switch l.Afectacion {
		case domain.AfectacionExonerado:
			exonerado = exonerado.Add(l.ValorVenta)
		case domain.AfectacionInafecto:
			inafecto = inafecto.Add(l.ValorVenta)
		default:
			gravado = gravado.Add(l.ValorVenta)
		}
	}
	return gravado, exonerado, inafecto
}

// LineaBaja es una factura dada de baja en la comunicación de baja.
type LineaBaja struct {
	Serie  string
	Numero int64
	Motivo string
}

// GenerarBaja construye el XML VoidedDocuments (CustomizationID 1.0) sin
// firmar. referencia (emisión de las facturas, todas del mismo día) y generado
// (día de la comunicación) son fechas calendario; ver FechaPeru.
func GenerarBaja(id string, referencia, generado time.Time, emisorRUC, emisorRazon string, lineas []LineaBaja) ([]byte, error) {
	if err := validarEmisor(emisorRUC, emisorRazon); err != nil {
		return nil, err
	}
	if len(lineas) == 0 {
		return nil, fmt.Errorf("ubl: comunicación de baja sin documentos")
	}
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	fmt.Fprintf(&b, `<VoidedDocuments xmlns="%s" xmlns:cac="%s" xmlns:cbc="%s" xmlns:ext="%s" xmlns:sac="%s">`,
		NsVoided, NsCAC, NsCBC, NsExt, NsSAC)
	writeCabeceraResumen(&b, id, "1.0", referencia.Format("2006-01-02"), generado, emisorRUC, emisorRazon)
	for i, l := range lineas {
		motivo := strings.TrimSpace(l.Motivo)
		if motivo == "" {
			return nil, fmt.Errorf("ubl: %s-%d sin motivo de baja", l.Serie, l.Numero)
		}
		if len([]rune(motivo)) > 100 {
			motivo = string([]rune(motivo)[:100])
		}
		b.WriteString(`<sac:VoidedDocumentsLine>`)
		fmt.Fprintf(&b, `<cbc:LineID>%d</cbc:LineID>`, i+1)
		b.WriteString(`<cbc:DocumentTypeCode>01</cbc:DocumentTypeCode>`)
		fmt.Fprintf(&b, `<sac:DocumentSerialID>%s</sac:DocumentSerialID>`, esc(l.Serie))
		fmt.Fprintf(&b, `<sac:DocumentNumberID>%d</sac:DocumentNumberID>`, l.Numero)
		fmt.Fprintf(&b, `<sac:VoidReasonDescription>%s</sac:VoidReasonDescription>`, esc(motivo))
		b.WriteString(`</sac:VoidedDocumentsLine>`)
	}
	b.WriteString(`</VoidedDocuments>`)
	return b.Bytes(), nil
}

// writeCabeceraResumen escribe lo común de RC y RA: extensión vacía para la
// firma, versiones, ID, fechas, referencia a la firma y emisor.
func writeCabeceraResumen(b *bytes.Buffer, id, customization, referencia string, generado time.Time, ruc, razon string) {
	b.WriteString(`<ext:UBLExtensions><ext:UBLExtension><ext:ExtensionContent></ext:ExtensionContent></ext:UBLExtension></ext:UBLExtensions>`)
	b.WriteString(`<cbc:UBLVersionID>2.0</cbc:UBLVersionID>`)
	fmt.Fprintf(b, `<cbc:CustomizationID>%s</cbc:CustomizationID>`, customization)
	fmt.Fprintf(b, `<cbc:ID>%s</cbc:ID>`, esc(id))
	fmt.Fprintf(b, `<cbc:ReferenceDate>%s</cbc:ReferenceDate>`, referencia)
	fmt.Fprintf(b, `<cbc:IssueDate>%s</cbc:IssueDate>`, generado.Format("2006-01-02"))

	b.WriteString(`<cac:Signature>`)
	fmt.Fprintf(b, `<cbc:ID>%s</cbc:ID>`, esc(ruc))
	b.WriteString(`<cac:SignatoryParty><cac:PartyIdentification>`)
	fmt.Fprintf(b, `<cbc:ID>%s</cbc:ID>`, esc(ruc))
	b.WriteString(`</cac:PartyIdentification><cac:PartyName>`)
	fmt.Fprintf(b, `<cbc:Name>%s</cbc:Name>`, esc(razon))
	b.WriteString(`</cac:PartyName></cac:SignatoryParty>`)
	b.WriteString(`<cac:DigitalSignatureAttachment><cac:ExternalReference>`)
	fmt.Fprintf(b, `<cbc:URI>#%s</cbc:URI>`, SignatureID)
	b.WriteString(`</cac:ExternalReference></cac:DigitalSignatureAttachment></cac:Signature>`)

	b.WriteString(`<cac:AccountingSupplierParty>`)
	fmt.Fprintf(b, `<cbc:CustomerAssignedAccountID>%s</cbc:CustomerAssignedAccountID>`, esc(ruc))
	b.WriteString(`<cbc:AdditionalAccountID>6</cbc:AdditionalAccountID>`)
	fmt.Fprintf(b, `<cac:Party><cac:PartyLegalEntity><cbc:RegistrationName>%s</cbc:RegistrationName></cac:PartyLegalEntity></cac:Party>`, esc(razon))
	b.WriteString(`</cac:AccountingSupplierParty>`)
}

func validarEmisor(ruc, razon string) error {
	if len(ruc) != 11 || !soloDigitos(ruc) {
		return fmt.Errorf("ubl: RUC del emisor inválido: %q", ruc)
	}
	if strings.TrimSpace(razon) == "" {
		return fmt.Errorf("ubl: razón social del emisor vacía")
	}
	return nil
}
