package apitest

import (
	"net/http"
	"testing"
)

func TestAPI_SeriesRBAC(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)

	res := h.request(t, http.MethodPost, "/api/v1/series", seed.Token, map[string]any{
		"tipo": "factura", "serie": "F001", "siguiente": 7,
	})
	requireStatus(t, res, http.StatusCreated)
	var serie struct {
		EmpresaID string `json:"empresa_id"`
		Tipo      string `json:"tipo"`
		Serie     string `json:"serie"`
		Siguiente int64  `json:"siguiente"`
	}
	decodeResponse(t, res, &serie)
	if serie.EmpresaID != seed.EmpresaID || serie.Tipo != "factura" || serie.Serie != "F001" || serie.Siguiente != 7 {
		t.Fatalf("serie creada inesperada: %+v", serie)
	}

	res = h.request(t, http.MethodGet, "/api/v1/series", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var series []struct {
		Serie string `json:"serie"`
	}
	decodeResponse(t, res, &series)
	if len(series) != 1 || series[0].Serie != "F001" {
		t.Fatalf("series listadas inesperadas: %+v", series)
	}

	res = h.request(t, http.MethodPost, "/api/v1/series", seed.Token, map[string]any{
		"tipo": "boleta", "serie": "F002",
	})
	requireStatus(t, res, http.StatusBadRequest)
	res.Body.Close()

	cajeroToken := seedCajero(t, h, seed.EmpresaID)
	res = h.request(t, http.MethodPost, "/api/v1/series", cajeroToken, map[string]any{
		"tipo": "boleta", "serie": "B001",
	})
	requireStatus(t, res, http.StatusForbidden)
	res.Body.Close()

	res = h.request(t, http.MethodPatch, "/api/v1/series", cajeroToken, map[string]any{
		"tipo": "factura", "serie": "F001", "siguiente": 99,
	})
	requireStatus(t, res, http.StatusForbidden)
	res.Body.Close()

	// El cajero si puede listarlas: las necesita para elegir serie en la caja.
	res = h.request(t, http.MethodGet, "/api/v1/series", cajeroToken, nil)
	requireStatus(t, res, http.StatusOK)
	var seriesCajero []struct {
		Serie string `json:"serie"`
	}
	decodeResponse(t, res, &seriesCajero)
	if len(seriesCajero) != 1 || seriesCajero[0].Serie != "F001" {
		t.Fatalf("series para cajero inesperadas: %+v", seriesCajero)
	}
}

func TestAPI_EmpresasMe(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)

	res := h.request(t, http.MethodGet, "/api/v1/empresas/me", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var empresa struct {
		ID          string `json:"id"`
		RazonSocial string `json:"razon_social"`
	}
	decodeResponse(t, res, &empresa)
	if empresa.ID != seed.EmpresaID || empresa.RazonSocial != "Empresa API SAC" {
		t.Fatalf("empresa inesperada: %+v", empresa)
	}

	res = h.request(t, http.MethodPatch, "/api/v1/empresas/me", seed.Token, map[string]any{
		"razon_social":     "Empresa Actualizada SAC",
		"domicilio_fiscal": "Arequipa",
	})
	requireStatus(t, res, http.StatusOK)
	var actualizada struct {
		RazonSocial     string `json:"razon_social"`
		DomicilioFiscal string `json:"domicilio_fiscal"`
	}
	decodeResponse(t, res, &actualizada)
	if actualizada.RazonSocial != "Empresa Actualizada SAC" || actualizada.DomicilioFiscal != "Arequipa" {
		t.Fatalf("empresa actualizada inesperada: %+v", actualizada)
	}
}

// Retroceder "siguiente" hasta un numero ya emitido dejaria la serie
// bloqueada (cada emision chocaria con el UNIQUE): se rechaza con 400.
func TestAPI_Series_NoRetrocedeCorrelativoEmitido(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmisionReady(t)

	res, comp := h.emitir(t, seed.Token, "serie-retrocede", 1)
	requireStatus(t, res, http.StatusCreated)
	if comp.Numero != 1 {
		t.Fatalf("numero emitido = %d; want 1", comp.Numero)
	}

	res = h.request(t, http.MethodPatch, "/api/v1/series", seed.Token, map[string]any{
		"tipo": "boleta", "serie": "B001", "siguiente": 1,
	})
	requireStatus(t, res, http.StatusBadRequest)
	res.Body.Close()

	res = h.request(t, http.MethodPatch, "/api/v1/series", seed.Token, map[string]any{
		"tipo": "boleta", "serie": "B001", "siguiente": 5,
	})
	requireStatus(t, res, http.StatusOK)
	res.Body.Close()

	res, comp = h.emitir(t, seed.Token, "serie-salta", 1)
	requireStatus(t, res, http.StatusCreated)
	if comp.Numero != 5 {
		t.Fatalf("numero tras saltar = %d; want 5", comp.Numero)
	}
}
