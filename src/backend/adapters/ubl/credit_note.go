package ubl

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
)

// NsCreditNote es el esquema UBL 2.1 de la nota de crédito (tipo 07).
const NsCreditNote = "urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"

// generarNotaCredito construye el XML CreditNote (CustomizationID 2.0) de una
// nota de crédito que modifica una factura (01) o boleta (03). Sigue el orden
// del XSD de UBL 2.1: DiscrepancyResponse (motivo, catálogo 09) y
// BillingReference (documento modificado) van antes de la firma.
func generarNotaCredito(c *domain.Comprobante, emisorRUC, emisorRazon string) ([]byte, error) {
	ref := c.Referencia
	if ref == nil || strings.TrimSpace(ref.Serie) == "" || ref.Numero <= 0 {
		return nil, fmt.Errorf("ubl: la nota de crédito necesita el comprobante que modifica")
	}
	tipoRef := ""
	switch ref.Tipo {
	case domain.TipoFactura:
		tipoRef = "01"
	case domain.TipoBoleta:
		tipoRef = "03"
	default:
		return nil, fmt.Errorf("ubl: una nota de crédito solo modifica facturas o boletas (%q)", ref.Tipo)
	}
	if strings.TrimSpace(ref.Motivo) == "" {
		return nil, fmt.Errorf("ubl: motivo de la nota de crédito requerido")
	}
	if !strings.HasPrefix(strings.ToUpper(c.Serie), strings.ToUpper(ref.Serie[:1])) {
		return nil, fmt.Errorf("ubl: la serie %s no corresponde a %s", c.Serie, ref.Serie)
	}
	cliScheme, cliNumero, cliNombre := datosCliente(c.Cliente)
	if ref.Tipo == domain.TipoFactura && cliScheme != "6" {
		return nil, fmt.Errorf("ubl: la nota de una factura requiere cliente con RUC")
	}
	sustento := strings.TrimSpace(ref.Sustento)
	if sustento == "" {
		sustento = "NOTA DE CREDITO"
	}
	referencia := fmt.Sprintf("%s-%d", ref.Serie, ref.Numero)
	emision := c.CreadoEn.In(zonaPeru)

	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	fmt.Fprintf(&b, `<CreditNote xmlns="%s" xmlns:cac="%s" xmlns:cbc="%s" xmlns:ext="%s">`, NsCreditNote, NsCAC, NsCBC, NsExt)
	b.WriteString(`<ext:UBLExtensions><ext:UBLExtension><ext:ExtensionContent></ext:ExtensionContent></ext:UBLExtension></ext:UBLExtensions>`)
	b.WriteString(`<cbc:UBLVersionID>2.1</cbc:UBLVersionID>`)
	b.WriteString(`<cbc:CustomizationID>2.0</cbc:CustomizationID>`)
	fmt.Fprintf(&b, `<cbc:ID>%s-%d</cbc:ID>`, esc(c.Serie), c.Numero)
	fmt.Fprintf(&b, `<cbc:IssueDate>%s</cbc:IssueDate>`, emision.Format("2006-01-02"))
	fmt.Fprintf(&b, `<cbc:IssueTime>%s</cbc:IssueTime>`, emision.Format("15:04:05"))
	fmt.Fprintf(&b, `<cbc:DocumentCurrencyCode listID="ISO 4217 Alpha" listName="Currency" listAgencyName="United Nations Economic Commission for Europe">%s</cbc:DocumentCurrencyCode>`, Moneda)

	b.WriteString(`<cac:DiscrepancyResponse>`)
	fmt.Fprintf(&b, `<cbc:ReferenceID>%s</cbc:ReferenceID>`, esc(referencia))
	fmt.Fprintf(&b, `<cbc:ResponseCode listAgencyName="PE:SUNAT" listName="Tipo de nota de credito" listURI="urn:pe:gob:sunat:cpe:see:gem:catalogos:catalogo09">%s</cbc:ResponseCode>`, esc(ref.Motivo))
	fmt.Fprintf(&b, `<cbc:Description>%s</cbc:Description>`, esc(sustento))
	b.WriteString(`</cac:DiscrepancyResponse>`)

	b.WriteString(`<cac:BillingReference><cac:InvoiceDocumentReference>`)
	fmt.Fprintf(&b, `<cbc:ID>%s</cbc:ID>`, esc(referencia))
	fmt.Fprintf(&b, `<cbc:DocumentTypeCode listAgencyName="PE:SUNAT" listName="Tipo de Documento" listURI="urn:pe:gob:sunat:cpe:see:gem:catalogos:catalogo01">%s</cbc:DocumentTypeCode>`, tipoRef)
	b.WriteString(`</cac:InvoiceDocumentReference></cac:BillingReference>`)

	writeFirmaYPartes(&b, emisorRUC, emisorRazon, cliScheme, cliNumero, cliNombre)
	writeTaxTotal(&b, c)

	b.WriteString(`<cac:LegalMonetaryTotal>`)
	fmt.Fprintf(&b, `<cbc:LineExtensionAmount currencyID="%s">%s</cbc:LineExtensionAmount>`, Moneda, dec(c.ValorVenta))
	fmt.Fprintf(&b, `<cbc:TaxInclusiveAmount currencyID="%s">%s</cbc:TaxInclusiveAmount>`, Moneda, dec(c.Total))
	fmt.Fprintf(&b, `<cbc:PayableAmount currencyID="%s">%s</cbc:PayableAmount>`, Moneda, dec(c.Total))
	b.WriteString(`</cac:LegalMonetaryTotal>`)

	for i, l := range c.Lineas {
		writeLinea(&b, i+1, l, "CreditNoteLine", "CreditedQuantity")
	}
	b.WriteString(`</CreditNote>`)
	return b.Bytes(), nil
}
