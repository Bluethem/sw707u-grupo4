package ubl

import (
	"strings"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/shopspring/decimal"
)

func notaCreditoPrueba() *domain.Comprobante {
	return &domain.Comprobante{
		Tipo: domain.TipoNotaCredito, Serie: "FC01", Numero: 3,
		CreadoEn: time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC),
		Cliente:  &domain.DatosCliente{TipoDoc: "RUC", Numero: "20601144591", RazonSocial: "CLIENTE SAC"},
		Lineas: []domain.LineaComprobante{{
			Codigo: "P1", Descripcion: "Producto", Unidad: "NIU", Cantidad: 2,
			PrecioUnit: decimal.RequireFromString("59.00"), Afectacion: domain.AfectacionGravado,
			ValorVenta: decimal.RequireFromString("100.00"), IGV: decimal.RequireFromString("18.00"), Total: decimal.RequireFromString("118.00"),
		}},
		ValorVenta: decimal.RequireFromString("100.00"), IGV: decimal.RequireFromString("18.00"), Total: decimal.RequireFromString("118.00"),
		Referencia: &domain.ReferenciaNota{Tipo: domain.TipoFactura, Serie: "F001", Numero: 24, Motivo: "07", Sustento: "Devolución & cambio"},
	}
}

func TestGenerarNotaCredito(t *testing.T) {
	xml, err := Generar(notaCreditoPrueba(), "20100070970", "EMISOR SAC")
	if err != nil {
		t.Fatal(err)
	}
	s := string(xml)
	for _, want := range []string{
		`<CreditNote xmlns="` + NsCreditNote + `"`,
		`<cbc:ID>FC01-3</cbc:ID>`,
		`<cbc:ReferenceID>F001-24</cbc:ReferenceID>`,
		`catalogo09">07</cbc:ResponseCode>`,
		`<cbc:Description>Devolución &amp; cambio</cbc:Description>`,
		`catalogo01">01</cbc:DocumentTypeCode>`,
		`<cac:CreditNoteLine><cbc:ID>1</cbc:ID><cbc:CreditedQuantity`,
		`<cbc:PayableAmount currencyID="PEN">118.00</cbc:PayableAmount>`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("falta %q", want)
		}
	}
	// Orden del XSD: motivo y referencia antes de la firma; firma antes de las partes.
	iDisc, iBill, iSig, iSup := strings.Index(s, "<cac:DiscrepancyResponse>"), strings.Index(s, "<cac:BillingReference>"),
		strings.Index(s, "<cac:Signature>"), strings.Index(s, "<cac:AccountingSupplierParty>")
	if !(iDisc < iBill && iBill < iSig && iSig < iSup) {
		t.Fatalf("orden incorrecto: %d %d %d %d", iDisc, iBill, iSig, iSup)
	}
	if strings.Contains(s, "InvoiceLine") || strings.Contains(s, "PaymentTerms") {
		t.Fatal("una nota de crédito no lleva InvoiceLine ni PaymentTerms")
	}
}

func TestGenerarNotaCredito_SerieNoCoincide(t *testing.T) {
	c := notaCreditoPrueba()
	c.Serie = "BC01"
	if _, err := Generar(c, "20100070970", "EMISOR SAC"); err == nil {
		t.Fatal("una nota BC01 no puede modificar una factura F001")
	}
}
