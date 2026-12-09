package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/pdf"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/app"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/shopspring/decimal"
)

func comandoLibre(key, descripcion string, cantidad int64) app.EmitirLibreComando {
	return app.EmitirLibreComando{
		EmpresaID:      "e1",
		Tipo:           domain.TipoBoleta,
		Serie:          "B001",
		IdempotencyKey: key,
		Cliente:        &domain.DatosCliente{TipoDoc: "DNI", Numero: "12345678", RazonSocial: "Juan Perez"},
		Lineas: []app.EmitirLineaLibre{{
			Descripcion:    descripcion,
			Unidad:         "NIU",
			Cantidad:       cantidad,
			PrecioUnitario: decimal.RequireFromString("118.00"),
			Afectacion:     domain.AfectacionGravado,
		}},
	}
}

func TestEmitirLibre_SinCatalogoNiStock(t *testing.T) {
	seed(t, 10)

	got, created, err := nuevoEmisor(pdf.Fake{}).EmitirLibre(context.Background(), comandoLibre("libre-1", "Curso online", 1))
	if err != nil {
		t.Fatalf("EmitirLibre: %v", err)
	}
	if !created {
		t.Fatal("created = false; want true")
	}
	if got.Total.StringFixed(2) != "118.00" || got.IGV.StringFixed(2) != "18.00" {
		t.Fatalf("totales = %s/%s; want 118.00/18.00", got.Total, got.IGV)
	}
	if len(got.Lineas) != 1 {
		t.Fatalf("lineas=%d", len(got.Lineas))
	}
	linea := got.Lineas[0]
	if linea.ProductoID != "" || linea.Descripcion != "Curso online" || linea.Unidad != "NIU" {
		t.Fatalf("linea=%+v", linea)
	}
	if stock := queryInt64(t, `SELECT cantidad FROM productos_stock WHERE empresa_id='e1' AND producto_id='p1'`); stock != 10 {
		t.Fatalf("stock = %d; want 10 (las líneas libres no descuentan)", stock)
	}
	if outbox := queryInt64(t, `SELECT count(*) FROM outbox_envios`); outbox != 1 {
		t.Fatalf("outbox = %d; want 1", outbox)
	}
}

func TestEmitirLibre_Idempotente(t *testing.T) {
	seed(t, 10)
	emisor := nuevoEmisor(pdf.Fake{})

	primero, created, err := emisor.EmitirLibre(context.Background(), comandoLibre("libre-idem", "Mentoría", 1))
	if err != nil || !created {
		t.Fatalf("primera emisión: created=%v err=%v", created, err)
	}
	segundo, created, err := emisor.EmitirLibre(context.Background(), comandoLibre("libre-idem", "Mentoría", 1))
	if err != nil {
		t.Fatalf("segunda emisión: %v", err)
	}
	if created {
		t.Fatal("la segunda emisión no debe crear otro comprobante")
	}
	if segundo.ID != primero.ID {
		t.Fatalf("id=%q want %q", segundo.ID, primero.ID)
	}
	if comprobantes := queryInt64(t, `SELECT count(*) FROM comprobantes`); comprobantes != 1 {
		t.Fatalf("comprobantes = %d; want 1", comprobantes)
	}
}

func TestEmitirLibre_ValidaLineas(t *testing.T) {
	seed(t, 10)
	emisor := nuevoEmisor(pdf.Fake{})

	casos := []struct {
		nombre string
		cmd    app.EmitirLibreComando
	}{
		{"sin lineas", app.EmitirLibreComando{EmpresaID: "e1", Tipo: domain.TipoBoleta, Serie: "B001", IdempotencyKey: "x"}},
		{"sin descripcion", comandoLibre("x", "  ", 1)},
		{"cantidad cero", comandoLibre("x", "Curso", 0)},
	}
	for _, caso := range casos {
		_, _, err := emisor.EmitirLibre(context.Background(), caso.cmd)
		if err == nil {
			t.Fatalf("%s: se esperaba error", caso.nombre)
		}
		if caso.nombre == "sin descripcion" && !strings.Contains(err.Error(), "descripcion") {
			t.Fatalf("%s: error=%v", caso.nombre, err)
		}
	}
}
