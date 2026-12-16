package ubl_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/ubl"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/beevik/etree"
)

func boletaBase(numero int64) *domain.Comprobante {
	c := facturaBase()
	c.Tipo, c.Serie, c.Numero = domain.TipoBoleta, "B001", numero
	c.Cliente = nil
	return c
}

func parsear(t *testing.T, xml []byte) *etree.Element {
	t.Helper()
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(xml); err != nil {
		t.Fatalf("XML mal formado: %v\n%s", err, xml)
	}
	return doc.Root()
}

func TestFechaPeruEIDResumen(t *testing.T) {
	// 03:30 UTC del 21 = 22:30 del 20 en Lima.
	f := ubl.FechaPeru(fechaEmision)
	if got := f.Format("2006-01-02"); got != "2026-10-20" {
		t.Fatalf("FechaPeru = %s; want 2026-10-20", got)
	}
	if got := ubl.IDResumen("RC", f, 3); got != "RC-20261020-3" {
		t.Fatalf("IDResumen = %s", got)
	}
}

func TestGenerarResumen_EstructuraYCondiciones(t *testing.T) {
	ref := ubl.FechaPeru(fechaEmision)
	gen := ref.AddDate(0, 0, 1)
	conDNI := boletaBase(2)
	conDNI.Cliente = &domain.DatosCliente{TipoDoc: "DNI", Numero: "45678912", RazonSocial: "Ana Pérez"}

	xml, err := ubl.GenerarResumen("RC-20261021-1", ref, gen, rucEmisor, razonEmisor, []ubl.LineaResumen{
		{Comprobante: boletaBase(1)},
		{Comprobante: conDNI, Anular: true},
	})
	if err != nil {
		t.Fatalf("GenerarResumen: %v", err)
	}
	root := parsear(t, xml)
	if root.Tag != "SummaryDocuments" || root.SelectAttrValue("xmlns", "") != ubl.NsSummary {
		t.Fatalf("raíz %s xmlns=%s", root.Tag, root.SelectAttrValue("xmlns", ""))
	}
	for path, want := range map[string]string{
		"cbc:CustomizationID": "1.1",
		"cbc:ID":              "RC-20261021-1",
		"cbc:ReferenceDate":   "2026-10-20",
		"cbc:IssueDate":       "2026-10-21",
		"cac:AccountingSupplierParty/cbc:CustomerAssignedAccountID": rucEmisor,
	} {
		if got := texto(t, root, path); got != want {
			t.Errorf("%s = %q; want %q", path, got, want)
		}
	}
	if root.FindElement("ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent") == nil {
		t.Fatal("falta ExtensionContent para la firma")
	}
	lineas := root.SelectElements("SummaryDocumentsLine")
	if len(lineas) != 2 {
		t.Fatalf("líneas = %d; want 2", len(lineas))
	}
	if got := texto(t, lineas[0], "cac:Status/cbc:ConditionCode"); got != "1" {
		t.Errorf("condición boleta 1 = %s; want 1", got)
	}
	if lineas[0].FindElement("cac:AccountingCustomerParty") != nil {
		t.Error("boleta sin documento no debe informar adquirente")
	}
	if got := texto(t, lineas[1], "cac:Status/cbc:ConditionCode"); got != "3" {
		t.Errorf("condición boleta anulada = %s; want 3", got)
	}
	if got := texto(t, lineas[1], "cac:AccountingCustomerParty/cbc:AdditionalAccountID"); got != "1" {
		t.Errorf("tipo doc DNI = %s; want 1", got)
	}
	if got := texto(t, lineas[0], "sac:TotalAmount"); got != "118.00" {
		t.Errorf("total = %s", got)
	}
	if got := texto(t, lineas[0], "sac:BillingPayment/cbc:PaidAmount"); got != "100.00" {
		t.Errorf("gravado = %s", got)
	}
}

func TestGenerarResumen_Rechaza(t *testing.T) {
	ref := ubl.FechaPeru(fechaEmision)
	casos := map[string][]ubl.LineaResumen{
		"vacío":      nil,
		"factura":    {{Comprobante: facturaBase()}},
		"otra fecha": {{Comprobante: func() *domain.Comprobante { b := boletaBase(1); b.CreadoEn = b.CreadoEn.Add(48 * time.Hour); return b }()}},
	}
	for nombre, lineas := range casos {
		if _, err := ubl.GenerarResumen("RC-20261021-1", ref, ref, rucEmisor, razonEmisor, lineas); err == nil {
			t.Errorf("%s: se esperaba error", nombre)
		}
	}
	if _, err := ubl.GenerarResumen("RC-1", ref, ref, "123", razonEmisor, []ubl.LineaResumen{{Comprobante: boletaBase(1)}}); err == nil {
		t.Error("RUC inválido: se esperaba error")
	}
}

func TestGenerarBaja(t *testing.T) {
	ref := ubl.FechaPeru(fechaEmision)
	xml, err := ubl.GenerarBaja("RA-20261021-1", ref, ref.AddDate(0, 0, 1), rucEmisor, razonEmisor,
		[]ubl.LineaBaja{{Serie: "F001", Numero: 7, Motivo: "Error en el RUC del cliente & otros"}})
	if err != nil {
		t.Fatalf("GenerarBaja: %v", err)
	}
	root := parsear(t, xml)
	if root.Tag != "VoidedDocuments" || root.SelectAttrValue("xmlns", "") != ubl.NsVoided {
		t.Fatalf("raíz %s", root.Tag)
	}
	if got := texto(t, root, "cbc:CustomizationID"); got != "1.0" {
		t.Errorf("CustomizationID = %s", got)
	}
	linea := root.FindElement("sac:VoidedDocumentsLine")
	if linea == nil {
		t.Fatal("falta VoidedDocumentsLine")
	}
	if got := texto(t, linea, "sac:DocumentSerialID"); got != "F001" {
		t.Errorf("serie = %s", got)
	}
	if got := texto(t, linea, "sac:VoidReasonDescription"); !strings.Contains(got, "& otros") {
		t.Errorf("motivo = %q", got)
	}
	if _, err := ubl.GenerarBaja("RA-1", ref, ref, rucEmisor, razonEmisor, []ubl.LineaBaja{{Serie: "F001", Numero: 1}}); err == nil {
		t.Error("baja sin motivo: se esperaba error")
	}
}
