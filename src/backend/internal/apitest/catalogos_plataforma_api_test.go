package apitest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestAPI_CatalogosSunat_ParametrosYCajeros(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	platform := h.SeedPlatformAdmin(t)
	superToken, status := h.login(t, platform.Email, platform.Password)
	if status != http.StatusOK {
		t.Fatalf("login superadmin: %d", status)
	}

	// La empresa ve solo lo habilitado: 6 unidades y 3 afectaciones.
	res := h.request(t, http.MethodGet, "/api/v1/catalogos-sunat", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var habilitados struct {
		Unidades     []struct{ Codigo string } `json:"unidades"`
		Afectaciones []struct{ Valor string }  `json:"afectaciones"`
	}
	decodeResponse(t, res, &habilitados)
	if len(habilitados.Unidades) != 6 || len(habilitados.Afectaciones) != 3 {
		t.Fatalf("habilitados=%+v", habilitados)
	}

	// Solo el superadmin administra los catálogos.
	res = h.request(t, http.MethodGet, "/api/v1/plataforma/catalogos-sunat?catalogo=03", seed.Token, nil)
	requireStatus(t, res, http.StatusForbidden)

	// No se habilita una afectación que el sistema no sabe calcular.
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/catalogos-sunat/07/40", superToken,
		map[string]any{"habilitado": true})
	requireStatus(t, res, http.StatusConflict)

	// Crear, habilitar y usar una unidad nueva.
	res = h.request(t, http.MethodPost, "/api/v1/plataforma/catalogos-sunat", superToken,
		map[string]any{"catalogo": "03", "codigo": "xyz", "descripcion": "Unidad de prueba"})
	requireStatus(t, res, http.StatusCreated)
	res = h.request(t, http.MethodPost, "/api/v1/plataforma/catalogos-sunat", superToken,
		map[string]any{"catalogo": "03", "codigo": "XYZ", "descripcion": "Repetida"})
	requireStatus(t, res, http.StatusConflict)
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/catalogos-sunat/03/XYZ", superToken,
		map[string]any{"habilitado": true})
	requireStatus(t, res, http.StatusOK)
	res = h.request(t, http.MethodPatch, "/api/v1/configuracion/catalogo", seed.Token,
		map[string]any{"unidades_permitidas": []string{"NIU", "XYZ"}})
	requireStatus(t, res, http.StatusOK)
	// Una unidad deshabilitada no se puede elegir.
	res = h.request(t, http.MethodPatch, "/api/v1/configuracion/catalogo", seed.Token,
		map[string]any{"unidades_permitidas": []string{"NIU", "GRM"}})
	requireStatus(t, res, http.StatusBadRequest)

	// Al deshabilitarla, deja de valer para la empresa aunque esté guardada.
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/catalogos-sunat/03/XYZ", superToken,
		map[string]any{"habilitado": false})
	requireStatus(t, res, http.StatusOK)
	res = h.request(t, http.MethodGet, "/api/v1/configuracion/catalogo", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var cfg struct {
		Unidades []string `json:"unidades_permitidas"`
	}
	decodeResponse(t, res, &cfg)
	if strings.Join(cfg.Unidades, ",") != "NIU" {
		t.Fatalf("unidades efectivas=%v", cfg.Unidades)
	}
	res = h.request(t, http.MethodDelete, "/api/v1/plataforma/catalogos-sunat/03/XYZ", superToken, nil)
	requireStatus(t, res, http.StatusNoContent)

	// Una unidad usada por productos no se elimina.
	res = h.request(t, http.MethodPost, "/api/v1/productos", seed.Token, map[string]any{
		"codigo": "P-1", "descripcion": "Producto", "unidad": "NIU", "precio": "10.00", "afectacion": "gravado",
	})
	requireStatus(t, res, http.StatusCreated)
	res = h.request(t, http.MethodDelete, "/api/v1/plataforma/catalogos-sunat/03/NIU", superToken, nil)
	requireStatus(t, res, http.StatusConflict)

	// Parámetros: rango validado.
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/parametros/catalogo.carga_max_filas_tope", superToken,
		map[string]any{"valor": "0"})
	requireStatus(t, res, http.StatusBadRequest)
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/parametros/catalogo.carga_max_filas_tope", superToken,
		map[string]any{"valor": "100"})
	requireStatus(t, res, http.StatusOK)
	res = h.request(t, http.MethodPatch, "/api/v1/configuracion/catalogo", seed.Token,
		map[string]any{"carga_max_filas": 150})
	requireStatus(t, res, http.StatusBadRequest)

	// Cajeros: límite 2 fijado por el superadmin.
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/empresas/"+seed.EmpresaID, superToken,
		map[string]any{"max_cajeros": 2})
	requireStatus(t, res, http.StatusOK)
	var ids []string
	for i := 1; i <= 2; i++ {
		res = h.request(t, http.MethodPost, "/api/v1/usuarios", seed.Token, map[string]any{
			"email": fmt.Sprintf("cajero%d@empresa.test", i), "password": "Cajero123!", "nombre": "Cajero", "rol": "cajero",
		})
		requireStatus(t, res, http.StatusCreated)
		var u struct {
			ID string `json:"id"`
		}
		decodeResponse(t, res, &u)
		ids = append(ids, u.ID)
	}
	res = h.request(t, http.MethodPost, "/api/v1/usuarios", seed.Token, map[string]any{
		"email": "cajero3@empresa.test", "password": "Cajero123!", "nombre": "Cajero", "rol": "cajero",
	})
	requireStatus(t, res, http.StatusConflict)
	res = h.request(t, http.MethodGet, "/api/v1/usuarios/limite-cajeros", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var limite struct {
		Max     *int `json:"max_cajeros"`
		Activos int  `json:"cajeros_activos"`
	}
	decodeResponse(t, res, &limite)
	if limite.Max == nil || *limite.Max != 2 || limite.Activos != 2 {
		t.Fatalf("limite=%+v", limite)
	}
	// No se baja el límite por debajo de los activos.
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/empresas/"+seed.EmpresaID, superToken,
		map[string]any{"max_cajeros": 1})
	requireStatus(t, res, http.StatusConflict)
	// Desactivar uno libera el cupo; reactivarlo con el cupo lleno falla.
	res = h.request(t, http.MethodPatch, "/api/v1/usuarios", seed.Token, map[string]any{"id": ids[0], "activo": false})
	requireStatus(t, res, http.StatusOK)
	res = h.request(t, http.MethodPost, "/api/v1/usuarios", seed.Token, map[string]any{
		"email": "cajero3@empresa.test", "password": "Cajero123!", "nombre": "Cajero", "rol": "cajero",
	})
	requireStatus(t, res, http.StatusCreated)
	res = h.request(t, http.MethodPatch, "/api/v1/usuarios", seed.Token, map[string]any{"id": ids[0], "activo": true})
	requireStatus(t, res, http.StatusConflict)
	// 0 = sin límite.
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/empresas/"+seed.EmpresaID, superToken,
		map[string]any{"max_cajeros": 0})
	requireStatus(t, res, http.StatusOK)
	res = h.request(t, http.MethodPatch, "/api/v1/usuarios", seed.Token, map[string]any{"id": ids[0], "activo": true})
	requireStatus(t, res, http.StatusOK)
}
