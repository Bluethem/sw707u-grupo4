package apitest

// Datos de la empresa (PATCH /api/v1/empresas/me): reglas que protegen la
// coherencia con SUNAT y con los comprobantes ya emitidos.

import (
	"net/http"
	"strings"
	"testing"
)

func patchEmpresa(t *testing.T, h *harness, token string, body map[string]any) (int, string) {
	t.Helper()
	res := h.request(t, http.MethodPatch, "/api/v1/empresas/me", token, body)
	defer res.Body.Close()
	var out struct {
		Error  string `json:"error"`
		RUC    string `json:"ruc"`
		Regim  string `json:"regimen"`
		Activa bool   `json:"activa"`
	}
	decodeResponse(t, res, &out)
	return res.StatusCode, out.Error
}

func TestAPI_Empresa_Reglas(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)

	res := h.request(t, http.MethodGet, "/api/v1/empresas/me", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var empresa struct {
		RUCEditable bool `json:"ruc_editable"`
	}
	decodeResponse(t, res, &empresa)
	if !empresa.RUCEditable {
		t.Fatalf("sin comprobantes el RUC debe ser editable")
	}

	casos := []struct {
		nombre string
		body   map[string]any
		status int
		texto  string
	}{
		// Desactivar la propia empresa dejaría a todos fuera sin forma de volver.
		{"desactivar la empresa", map[string]any{"activa": false}, http.StatusConflict, "desactivar"},
		{"regimen desconocido", map[string]any{"regimen": "inventado"}, http.StatusBadRequest, "regimen"},
		{"domicilio vacio", map[string]any{"domicilio_fiscal": "   "}, http.StatusBadRequest, "domicilio"},
		{"razon social vacia", map[string]any{"razon_social": ""}, http.StatusBadRequest, "razon social"},
		{"ruc invalido", map[string]any{"ruc": "20100070971"}, http.StatusBadRequest, ""},
		{"regimen mype", map[string]any{"regimen": "mype"}, http.StatusOK, ""},
		{"activa true no cambia nada", map[string]any{"activa": true}, http.StatusOK, ""},
		// Sin comprobantes emitidos el RUC todavía se puede corregir.
		{"corregir ruc sin comprobantes", map[string]any{"ruc": "20100070988"}, http.StatusOK, ""},
	}
	for _, c := range casos {
		status, msg := patchEmpresa(t, h, seed.Token, c.body)
		if status != c.status {
			t.Fatalf("%s: status %d (%q), se esperaba %d", c.nombre, status, msg, c.status)
		}
		if !strings.Contains(strings.ToLower(msg), c.texto) {
			t.Fatalf("%s: el error %q no menciona %q", c.nombre, msg, c.texto)
		}
	}
}

// Los PDF y XML de comprobantes ya emitidos se regeneran con los datos
// actuales de la empresa: cambiar el RUC los dejaría a nombre de otro
// contribuyente. Tras la primera emisión el RUC queda fijo.
func TestAPI_Empresa_RUCFijoTrasEmitir(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmisionReady(t)
	res, _ := h.emitir(t, seed.Token, "empresa-ruc-fijo", 1)
	requireStatus(t, res, http.StatusCreated)

	res = h.request(t, http.MethodGet, "/api/v1/empresas/me", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var empresa struct {
		RUCEditable bool `json:"ruc_editable"`
	}
	decodeResponse(t, res, &empresa)
	if empresa.RUCEditable {
		t.Fatalf("ruc_editable debe ser false tras emitir")
	}

	status, msg := patchEmpresa(t, h, seed.Token, map[string]any{"ruc": "20100070988"})
	if status != http.StatusConflict || !strings.Contains(msg, "comprobantes") {
		t.Fatalf("cambiar el RUC tras emitir: status %d (%q), se esperaba 409", status, msg)
	}
	// Reenviar el mismo RUC no es un cambio.
	if status, msg := patchEmpresa(t, h, seed.Token, map[string]any{"ruc": "20100070970"}); status != http.StatusOK {
		t.Fatalf("mismo RUC: status %d (%q)", status, msg)
	}
	if status, msg := patchEmpresa(t, h, seed.Token, map[string]any{"razon_social": "Nueva Razon SAC"}); status != http.StatusOK {
		t.Fatalf("razon social tras emitir: status %d (%q)", status, msg)
	}
}

func TestAPI_Empresa_SoloAdmin(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	h.crearUsuarioAPI(t, seed.Token, map[string]any{
		"email": "caja@empresa.test", "password": "Cajero123!", "nombre": "Caja", "rol": "cajero",
	})
	cajero, _ := h.login(t, "caja@empresa.test", "Cajero123!")
	for _, metodo := range []string{http.MethodGet, http.MethodPatch} {
		res := h.request(t, metodo, "/api/v1/empresas/me", cajero, map[string]any{"razon_social": "X"})
		requireStatus(t, res, http.StatusForbidden)
		res.Body.Close()
	}
}
