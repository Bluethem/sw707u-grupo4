package apitest

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
)

var padronTXT = []byte("RUC|NOMBRE O RAZ\xd3N SOCIAL|ESTADO DEL CONTRIBUYENTE|CONDICI\xd3N DE DOMICILIO|UBIGEO|TIPO DE V\xcdA|NOMBRE DE V\xcdA|C\xd3DIGO DE ZONA|TIPO DE ZONA|N\xdaMERO|INTERIOR|LOTE|DEPARTAMENTO|MANZANA|KIL\xd3METRO|\r\n" +
	"20100070970|SUPERMERCADOS PERUANOS SOCIEDAD ANONIMA|ACTIVO|HABIDO|150140|CAL.|MORELLI|-|-|181|INT. P-2|-|-|-|-|\r\n" +
	"10456789123|P\xc9REZ  GARC\xcdA ANA|BAJA DE OFICIO|NO HABIDO|-|-|-|-|-|-|-|-|-|-|-|\r\n")

type tareaPadronAPI struct {
	Estado    string `json:"estado"`
	Origen    string `json:"origen"`
	Registros int64  `json:"registros"`
	Error     string `json:"error"`
}

func (h *harness) esperarPadron(t *testing.T, token string) tareaPadronAPI {
	t.Helper()
	var tarea tareaPadronAPI
	for i := 0; i < 100; i++ {
		res := h.request(t, http.MethodGet, "/api/v1/plataforma/padron", token, nil)
		requireStatus(t, res, http.StatusOK)
		decodeResponse(t, res, &tarea)
		if tarea.Estado == "listo" || tarea.Estado == "error" {
			return tarea
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("la carga del padrón no terminó: %+v", tarea)
	return tarea
}

func (h *harness) subirPadron(t *testing.T, token, nombre string, contenido []byte) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, h.server.URL+"/api/v1/plataforma/padron/subir", bytes.NewReader(contenido))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Archivo", nombre)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestAPI_PadronCargaDesdeLaWeb(t *testing.T) {
	h := newHarness(t)
	// El padrón importado aquí no debe afectar a otras pruebas (que lo esperan vacío).
	t.Cleanup(func() { h.pool.Exec(context.Background(), `TRUNCATE padron_ruc`) }) //nolint:errcheck
	seed := h.SeedEmpresaAdmin(t)
	cajero := h.SeedUsuarioRol(t, seed.EmpresaID, gestiondomain.RolCajero)

	// Permisos y validaciones.
	res := h.request(t, http.MethodPost, "/api/v1/plataforma/padron/descargar", cajero, nil)
	requireStatus(t, res, http.StatusForbidden)
	requireStatus(t, h.subirPadron(t, seed.Token, "padron.pdf", padronTXT), http.StatusBadRequest)
	requireStatus(t, h.subirPadron(t, seed.Token, "padron.zip", []byte("no es zip")), http.StatusBadRequest)

	// Subir el TXT.
	res = h.subirPadron(t, seed.Token, "padron_reducido_ruc.txt", padronTXT)
	requireStatus(t, res, http.StatusAccepted)
	tarea := h.esperarPadron(t, seed.Token)
	if tarea.Estado != "listo" || tarea.Registros != 2 || tarea.Origen != "archivo" {
		t.Fatalf("tarea=%+v", tarea)
	}

	// Descargar "de SUNAT" (servidor falso que entrega el ZIP).
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	fw, _ := zw.Create("padron_reducido_ruc.txt")
	fw.Write(padronTXT[:len(padronTXT)-len("10456789123|P\xc9REZ  GARC\xcdA ANA|BAJA DE OFICIO|NO HABIDO|-|-|-|-|-|-|-|-|-|-|-|\r\n")]) //nolint:errcheck
	zw.Close()
	sunat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(zipBuf.Bytes()) //nolint:errcheck
	}))
	defer sunat.Close()
	h.padronCarga.URL = sunat.URL

	res = h.request(t, http.MethodPost, "/api/v1/plataforma/padron/descargar", seed.Token, nil)
	requireStatus(t, res, http.StatusAccepted)
	tarea = h.esperarPadron(t, seed.Token)
	if tarea.Estado != "listo" || tarea.Registros != 1 || tarea.Origen != "sunat" {
		t.Fatalf("tarea=%+v", tarea)
	}
	var n int
	if err := h.pool.QueryRow(t.Context(), `SELECT count(*) FROM padron_ruc`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("padron_ruc=%d err=%v", n, err)
	}
}
