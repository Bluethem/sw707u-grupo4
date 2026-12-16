package apitest

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Un error del proveedor (p. ej. token mal copiado) no gasta el límite: se
// cuenta como error, no como consumo.
func TestAPI_ConsultaRUC_ErroresNoCuentanComoConsumo(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	falso := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"success":false,"message":"token invalido"}`)) //nolint:errcheck
	}))
	defer falso.Close()
	h.consultaRUC.BaseURLs["apiperu"] = falso.URL

	res := h.request(t, http.MethodPatch, "/api/v1/plataforma/consulta-ruc/proveedores/apiperu", seed.Token,
		map[string]any{"token": "token-con-una-letra-de-menos", "limite_diario": 1})
	requireStatus(t, res, http.StatusOK)
	for i := 0; i < 3; i++ {
		res = h.request(t, http.MethodPost, "/api/v1/plataforma/consulta-ruc/probar", seed.Token,
			map[string]any{"ruc": "20100070970", "proveedor": "apiperu"})
		requireStatus(t, res, http.StatusBadGateway)
	}

	res = h.request(t, http.MethodGet, "/api/v1/plataforma/consulta-ruc", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var estado struct {
		Proveedores []struct {
			ID              string `json:"id"`
			Consultas       int64  `json:"consultas"`
			Errores         int64  `json:"errores"`
			Hoy             int64  `json:"consultas_hoy"`
			LimiteAlcanzado bool   `json:"limite_diario_alcanzado"`
		} `json:"proveedores"`
	}
	decodeResponse(t, res, &estado)
	for _, p := range estado.Proveedores {
		if p.ID != "apiperu" {
			continue
		}
		if p.Consultas != 0 || p.Hoy != 0 || p.Errores != 3 || p.LimiteAlcanzado {
			t.Fatalf("apiperu=%+v: los errores no deben contar como consumo", p)
		}
		return
	}
	t.Fatal("falta apiperu")
}
