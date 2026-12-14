package apitest

import (
	"context"
	"encoding/csv"
	"io"
	"net/http"
	"strings"
	"testing"
)

type notaCreditoDetalleAPI struct {
	ID         string `json:"id"`
	Tipo       string `json:"tipo"`
	Serie      string `json:"serie"`
	Numero     int64  `json:"numero"`
	Estado     string `json:"estado"`
	Total      string `json:"total"`
	Referencia *struct {
		ID     string `json:"id"`
		Serie  string `json:"serie"`
		Numero int64  `json:"numero"`
		Motivo string `json:"motivo"`
	} `json:"referencia"`
	Lineas []struct {
		ID         int64 `json:"id"`
		Cantidad   int64 `json:"cantidad"`
		Acreditado int64 `json:"acreditado"`
	} `json:"lineas"`
	NotasCredito []struct {
		Serie  string `json:"serie"`
		Estado string `json:"estado"`
	} `json:"notas_credito"`
}

func seedSeriesNC(t *testing.T, h *harness, empresaID string) {
	t.Helper()
	if _, err := h.pool.Exec(context.Background(), `
		INSERT INTO series_correlativos (empresa_id, tipo, serie, siguiente, activa)
		VALUES ($1, 'nota_credito', 'FC01', 1, true), ($1, 'nota_credito', 'BC01', 1, true)`, empresaID); err != nil {
		t.Fatalf("seed series NC: %v", err)
	}
}

func stockDe(t *testing.T, h *harness, empresaID, productoID string) int64 {
	t.Helper()
	var n int64
	if err := h.pool.QueryRow(context.Background(),
		`SELECT cantidad FROM productos_stock WHERE empresa_id = $1 AND producto_id = $2`, empresaID, productoID).Scan(&n); err != nil {
		t.Fatalf("leer stock: %v", err)
	}
	return n
}

func detalleComprobante(t *testing.T, h *harness, token, id string) notaCreditoDetalleAPI {
	t.Helper()
	res := h.request(t, http.MethodGet, "/api/v1/comprobantes/"+id, token, nil)
	requireStatus(t, res, http.StatusOK)
	var d notaCreditoDetalleAPI
	decodeResponse(t, res, &d)
	return d
}

func emitirNC(t *testing.T, h *harness, token, id, key string, body map[string]any) *http.Response {
	t.Helper()
	return h.requestWithHeaders(t, http.MethodPost, "/api/v1/comprobantes/"+id+"/nota-credito", token,
		body, map[string]string{"Idempotency-Key": key})
}

// La venta deja un movimiento "venta"; al aceptarse la baja el stock vuelve
// una sola vez (un segundo procesamiento no lo duplica).
func TestAPI_Baja_ReponeStock(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmisionReady(t)
	seedFacturaSeries(t, h, seed.EmpresaID)
	factura := emitirFactura(t, h, seed.Token, "baja-stock")
	if got := stockDe(t, h, seed.EmpresaID, "p1"); got != 9 {
		t.Fatalf("stock tras venta = %d; want 9", got)
	}
	var ventas int
	_ = h.pool.QueryRow(context.Background(), `SELECT count(*) FROM stock_movimientos WHERE comprobante_id = $1 AND tipo = 'venta'`, factura.ID).Scan(&ventas)
	if ventas != 1 {
		t.Fatalf("movimientos de venta = %d; want 1", ventas)
	}
	aceptarComprobante(t, h)
	res := h.request(t, http.MethodPost, "/api/v1/comprobantes/"+factura.ID+"/baja", seed.Token, map[string]string{"motivo": "Error"})
	requireStatus(t, res, http.StatusOK)
	aceptarComprobante(t, h)
	if got := stockDe(t, h, seed.EmpresaID, "p1"); got != 10 {
		t.Fatalf("stock tras anular = %d; want 10", got)
	}
	// Reponer otra vez es idempotente.
	if err := h.newProcesadorEnvio("accept").Stock.Reponer(context.Background(), factura.ID, "otra vez"); err != nil {
		t.Fatal(err)
	}
	if got := stockDe(t, h, seed.EmpresaID, "p1"); got != 10 {
		t.Fatalf("stock tras reponer dos veces = %d; want 10", got)
	}
}

func TestAPI_NotaCredito_DevolucionParcialYTotal(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmisionReady(t)
	seedFacturaSeries(t, h, seed.EmpresaID)
	seedSeriesNC(t, h, seed.EmpresaID)

	body := map[string]any{
		"tipo": "factura", "serie": "F001",
		"cliente": map[string]string{"tipo_doc": "RUC", "numero": "20100070970", "razon_social": "Cliente SAC"},
		"lineas":  []map[string]any{{"producto_id": "p1", "cantidad": int64(3), "precio_unitario": "118.00", "afectacion": "gravado"}},
	}
	res := h.requestWithHeaders(t, http.MethodPost, "/api/v1/comprobantes", seed.Token, body, map[string]string{"Idempotency-Key": "nc-factura"})
	requireStatus(t, res, http.StatusCreated)
	var factura comprobanteAPI
	decodeResponse(t, res, &factura)

	// Sin aceptar por SUNAT no se puede acreditar.
	requireStatus(t, emitirNC(t, h, seed.Token, factura.ID, "nc-pendiente",
		map[string]any{"motivo": "06", "sustento": "Devolución"}), http.StatusConflict)
	aceptarComprobante(t, h)
	if got := stockDe(t, h, seed.EmpresaID, "p1"); got != 7 {
		t.Fatalf("stock tras venta = %d; want 7", got)
	}

	det := detalleComprobante(t, h, seed.Token, factura.ID)
	lineaID := det.Lineas[0].ID

	// Devolución por ítem de 2 de 3.
	res = emitirNC(t, h, seed.Token, factura.ID, "nc-parcial",
		map[string]any{"motivo": "07", "sustento": "Cliente devuelve 2", "lineas": []map[string]any{{"linea_id": lineaID, "cantidad": 2}}})
	requireStatus(t, res, http.StatusCreated)
	var nota notaCreditoDetalleAPI
	decodeResponse(t, res, &nota)
	if nota.Tipo != "nota_credito" || nota.Serie != "FC01" || nota.Numero != 1 || nota.Total != "236" && nota.Total != "236.00" {
		t.Fatalf("nota inesperada: %+v", nota)
	}
	if nota.Referencia == nil || nota.Referencia.ID != factura.ID || nota.Referencia.Motivo != "07" {
		t.Fatalf("referencia inesperada: %+v", nota.Referencia)
	}
	// El stock vuelve recién cuando SUNAT acepta la nota.
	if got := stockDe(t, h, seed.EmpresaID, "p1"); got != 7 {
		t.Fatalf("stock antes de aceptar la nota = %d; want 7", got)
	}
	aceptarComprobante(t, h)
	if got := stockDe(t, h, seed.EmpresaID, "p1"); got != 9 {
		t.Fatalf("stock tras aceptar la nota = %d; want 9", got)
	}

	// No se puede devolver más de lo que falta (1).
	requireStatus(t, emitirNC(t, h, seed.Token, factura.ID, "nc-exceso",
		map[string]any{"motivo": "07", "sustento": "x", "lineas": []map[string]any{{"linea_id": lineaID, "cantidad": 2}}}), http.StatusConflict)
	// Un motivo total ya no aplica: tiene notas previas.
	requireStatus(t, emitirNC(t, h, seed.Token, factura.ID, "nc-total",
		map[string]any{"motivo": "06", "sustento": "x"}), http.StatusConflict)
	// Con notas vigentes ya no se anula con baja.
	requireStatus(t, h.request(t, http.MethodPost, "/api/v1/comprobantes/"+factura.ID+"/baja", seed.Token,
		map[string]string{"motivo": "x"}), http.StatusConflict)
	// Motivo no habilitado en el catálogo 09.
	requireStatus(t, emitirNC(t, h, seed.Token, factura.ID, "nc-motivo",
		map[string]any{"motivo": "04", "sustento": "descuento"}), http.StatusBadRequest)

	det = detalleComprobante(t, h, seed.Token, factura.ID)
	if det.Lineas[0].Acreditado != 2 || len(det.NotasCredito) != 1 || det.NotasCredito[0].Estado != "ACEPTADO" {
		t.Fatalf("detalle con notas inesperado: %+v", det)
	}
	// Idempotencia: misma key devuelve la misma nota.
	res = emitirNC(t, h, seed.Token, factura.ID, "nc-parcial",
		map[string]any{"motivo": "07", "sustento": "Cliente devuelve 2", "lineas": []map[string]any{{"linea_id": lineaID, "cantidad": 2}}})
	requireStatus(t, res, http.StatusOK)
}

func TestAPI_NotaCredito_AnulacionBoleta(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmisionReady(t)
	seedSeriesNC(t, h, seed.EmpresaID)
	res, boleta := h.emitir(t, seed.Token, "nc-boleta", 2)
	requireStatus(t, res, http.StatusCreated)
	aceptarComprobante(t, h)
	res = emitirNC(t, h, seed.Token, boleta.ID, "nc-boleta-01", map[string]any{"motivo": "01", "sustento": "Venta no realizada"})
	requireStatus(t, res, http.StatusCreated)
	var nota notaCreditoDetalleAPI
	decodeResponse(t, res, &nota)
	if nota.Serie != "BC01" || len(nota.Lineas) != 1 || nota.Lineas[0].Cantidad != 2 {
		t.Fatalf("nota de boleta inesperada: %+v", nota)
	}
	aceptarComprobante(t, h)
	if got := stockDe(t, h, seed.EmpresaID, "p1"); got != 10 {
		t.Fatalf("stock = %d; want 10", got)
	}
}

func TestAPI_NuevoRUS_BloqueaFactura(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmisionReady(t)
	seedFacturaSeries(t, h, seed.EmpresaID)
	if _, err := h.pool.Exec(context.Background(), `UPDATE empresas SET regimen = 'rus' WHERE id = $1`, seed.EmpresaID); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{
		"tipo": "factura", "serie": "F001",
		"cliente": map[string]string{"tipo_doc": "RUC", "numero": "20100070970", "razon_social": "Cliente SAC"},
		"lineas":  []map[string]any{{"producto_id": "p1", "cantidad": int64(1), "precio_unitario": "118.00", "afectacion": "gravado"}},
	}
	res := h.requestWithHeaders(t, http.MethodPost, "/api/v1/comprobantes", seed.Token, body, map[string]string{"Idempotency-Key": "rus-factura"})
	requireStatus(t, res, http.StatusConflict)
	reglas := h.request(t, http.MethodGet, "/api/v1/empresas/me/reglas", seed.Token, nil)
	requireStatus(t, reglas, http.StatusOK)
	var r struct {
		PermiteFactura bool `json:"permite_factura"`
	}
	decodeResponse(t, reglas, &r)
	if r.PermiteFactura {
		t.Fatal("Nuevo RUS no debe permitir facturas")
	}
	// Las boletas siguen permitidas.
	res, _ = h.emitir(t, seed.Token, "rus-boleta", 1)
	requireStatus(t, res, http.StatusCreated)
}

func TestAPI_Periodos_EstimacionYRegistro(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmisionReady(t)
	seedSeriesNC(t, h, seed.EmpresaID)
	if _, err := h.pool.Exec(context.Background(), `UPDATE empresas SET regimen = 'especial' WHERE id = $1`, seed.EmpresaID); err != nil {
		t.Fatal(err)
	}
	res, boleta := h.emitir(t, seed.Token, "periodo-1", 2) // 236.00 = 200 + 36 IGV
	requireStatus(t, res, http.StatusCreated)
	aceptarComprobante(t, h)
	res = emitirNC(t, h, seed.Token, boleta.ID, "periodo-nc", map[string]any{"motivo": "07", "sustento": "devuelve 1",
		"lineas": []map[string]any{{"linea_id": detalleComprobante(t, h, seed.Token, boleta.ID).Lineas[0].ID, "cantidad": 1}}})
	requireStatus(t, res, http.StatusCreated)
	aceptarComprobante(t, h)

	var periodo string
	_ = h.pool.QueryRow(context.Background(), `SELECT to_char(now() AT TIME ZONE 'America/Lima', 'YYYY-MM')`).Scan(&periodo)
	res = h.request(t, http.MethodPut, "/api/v1/periodos/"+periodo, seed.Token, map[string]any{"igv_compras": "10.00", "notas": "factura de luz"})
	requireStatus(t, res, http.StatusOK)

	res = h.request(t, http.MethodGet, "/api/v1/periodos?anio="+periodo[:4], seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var lista struct {
		Regimen  map[string]any `json:"regimen"`
		Periodos []struct {
			Periodo    string                                `json:"periodo"`
			Emitidos   int                                   `json:"emitidos"`
			Notas      int                                   `json:"notas_credito"`
			Ventas     struct{ Gravadas, IGV, Total string } `json:"ventas"`
			Estimacion struct {
				IGVResultado string `json:"igv_resultado"`
				Renta        string `json:"renta"`
			} `json:"estimacion"`
		} `json:"periodos"`
	}
	decodeResponse(t, res, &lista)
	if lista.Regimen == nil || lista.Regimen["codigo"] != "especial" {
		t.Fatalf("regimen = %+v", lista.Regimen)
	}
	var encontrado bool
	for _, p := range lista.Periodos {
		if p.Periodo != periodo {
			continue
		}
		encontrado = true
		// 2 vendidos - 1 devuelto: base 100, IGV 18; IGV a pagar 18 - 10 = 8; renta 1,5 % de 100 = 2 (redondeado).
		if p.Emitidos != 1 || p.Notas != 1 || p.Ventas.Gravadas != "100" || p.Ventas.IGV != "18" ||
			p.Estimacion.IGVResultado != "8" || p.Estimacion.Renta != "2" {
			t.Fatalf("periodo inesperado: %+v", p)
		}
	}
	if !encontrado {
		t.Fatalf("no está el periodo %s en %+v", periodo, lista.Periodos)
	}

	res = h.request(t, http.MethodPost, "/api/v1/periodos/"+periodo+"/cerrar", seed.Token, map[string]any{"cerrado": true})
	requireStatus(t, res, http.StatusOK)
	requireStatus(t, h.request(t, http.MethodPut, "/api/v1/periodos/"+periodo, seed.Token, map[string]any{"igv_compras": "1"}), http.StatusConflict)

	res = h.request(t, http.MethodGet, "/api/v1/periodos/registro-ventas.csv?desde="+periodo+"&hasta="+periodo, seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	data, _ := io.ReadAll(res.Body)
	res.Body.Close()
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\xEF\xBB\xBF")))
	r.Comma = ';'
	filas, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(filas) != 3 || filas[1][2] != "03" || filas[2][2] != "07" || filas[2][12] != "-118.00" || filas[2][15] != "B001" {
		t.Fatalf("registro de ventas inesperado: %v", filas)
	}
}

func TestAPI_Tareas(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	if _, err := h.pool.Exec(context.Background(), `UPDATE empresas SET regimen = '' WHERE id = $1`, seed.EmpresaID); err != nil {
		t.Fatal(err)
	}
	res := h.request(t, http.MethodGet, "/api/v1/tareas", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var out struct {
		Tareas []struct{ ID, Nivel string } `json:"tareas"`
	}
	decodeResponse(t, res, &out)
	ids := map[string]bool{}
	for _, tarea := range out.Tareas {
		ids[tarea.ID] = true
	}
	if !ids["regimen"] || !ids["sunat"] {
		t.Fatalf("tareas del admin = %+v", out.Tareas)
	}
	super := h.SeedPlatformAdmin(t)
	res = h.request(t, http.MethodGet, "/api/v1/tareas", super.Token, nil)
	requireStatus(t, res, http.StatusOK)
	decodeResponse(t, res, &out)
	ids = map[string]bool{}
	for _, tarea := range out.Tareas {
		ids[tarea.ID] = true
	}
	if !ids["cronograma"] || !ids["empresas-sin-regimen"] {
		t.Fatalf("tareas del superadmin = %+v", out.Tareas)
	}
}
