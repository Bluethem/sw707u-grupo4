package apitest

import (
	"net/http"
	"testing"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
)

// El administrador sube el logo; el cajero lo ve y consulta el catálogo de
// productos, pero no puede cambiar el logo ni los productos.
func TestAPI_EmpresaLogoYCatalogoCajero(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	cajero := h.SeedUsuarioRol(t, seed.EmpresaID, gestiondomain.RolCajero)

	var out struct {
		Logo *string `json:"logo"`
	}
	res := h.request(t, http.MethodGet, "/api/v1/empresas/me/logo", cajero, nil)
	requireStatus(t, res, http.StatusOK)
	decodeResponse(t, res, &out)
	if out.Logo != nil {
		t.Fatal("sin logo al inicio")
	}

	res = h.request(t, http.MethodPut, "/api/v1/empresas/me/logo", cajero, map[string]any{"logo": avatarPNG})
	requireStatus(t, res, http.StatusForbidden)
	for _, malo := range []string{"data:text/html;base64,PGgxPg==", "data:image/png;base64,PGgxPmhvbGE8L2gxPg=="} {
		res = h.request(t, http.MethodPut, "/api/v1/empresas/me/logo", seed.Token, map[string]any{"logo": malo})
		requireStatus(t, res, http.StatusBadRequest)
	}
	res = h.request(t, http.MethodPut, "/api/v1/empresas/me/logo", seed.Token, map[string]any{"logo": avatarPNG})
	requireStatus(t, res, http.StatusOK)

	res = h.request(t, http.MethodGet, "/api/v1/empresas/me/logo", cajero, nil)
	requireStatus(t, res, http.StatusOK)
	decodeResponse(t, res, &out)
	if out.Logo == nil || *out.Logo != avatarPNG {
		t.Fatalf("logo=%v", out.Logo)
	}

	var aud struct {
		Items []struct {
			Accion string `json:"accion"`
		} `json:"items"`
	}
	res = h.request(t, http.MethodGet, "/api/v1/auditoria?accion=empresa.logo_actualizado", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	decodeResponse(t, res, &aud)
	if len(aud.Items) != 1 {
		t.Fatalf("auditoria=%+v", aud.Items)
	}

	res = h.request(t, http.MethodPut, "/api/v1/empresas/me/logo", seed.Token, map[string]any{"logo": nil})
	requireStatus(t, res, http.StatusOK)
	res = h.request(t, http.MethodGet, "/api/v1/empresas/me/logo", seed.Token, nil)
	decodeResponse(t, res, &out)
	if out.Logo != nil {
		t.Fatal("el logo debía quitarse")
	}

	// Catálogo: el cajero lista y ve detalle, pero no crea productos.
	res = h.request(t, http.MethodGet, "/api/v1/productos?activo=true&limit=20", cajero, nil)
	requireStatus(t, res, http.StatusOK)
	res = h.request(t, http.MethodPost, "/api/v1/productos", cajero, map[string]any{
		"codigo": "X-1", "descripcion": "x", "unidad": "NIU", "precio": "1.00", "afectacion": "10",
	})
	requireStatus(t, res, http.StatusForbidden)
}
