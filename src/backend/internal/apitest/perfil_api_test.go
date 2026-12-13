package apitest

import (
	"net/http"
	"testing"
)

// PNG 1x1 válido.
const avatarPNG = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

func TestAPI_PerfilFotoYPreferencias(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)

	res := h.request(t, http.MethodGet, "/api/v1/auth/me/perfil", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var p struct {
		Avatar       *string        `json:"avatar"`
		Preferencias map[string]any `json:"preferencias"`
	}
	decodeResponse(t, res, &p)
	if p.Avatar != nil || len(p.Preferencias) != 0 {
		t.Fatalf("perfil inicial=%+v", p)
	}

	res = h.request(t, http.MethodPut, "/api/v1/auth/me/perfil", seed.Token, map[string]any{
		"avatar": avatarPNG, "preferencias": map[string]any{"pagina_inicio": "/caja"},
	})
	requireStatus(t, res, http.StatusOK)
	// Cambiar solo las preferencias conserva la foto.
	res = h.request(t, http.MethodPut, "/api/v1/auth/me/perfil", seed.Token, map[string]any{
		"preferencias": map[string]any{"pagina_inicio": "/admin", "menu_cerrado": []string{"Análisis"}},
	})
	requireStatus(t, res, http.StatusOK)
	decodeResponse(t, res, &p)
	if p.Avatar == nil || *p.Avatar != avatarPNG || p.Preferencias["pagina_inicio"] != "/admin" {
		t.Fatalf("perfil=%+v", p)
	}

	for _, malo := range []map[string]any{
		{"avatar": "data:text/html;base64,PGgxPg=="},
		{"avatar": "data:image/png;base64,PGgxPmhvbGE8L2gxPg=="},
		{"preferencias": []string{"no", "objeto"}},
	} {
		res = h.request(t, http.MethodPut, "/api/v1/auth/me/perfil", seed.Token, malo)
		requireStatus(t, res, http.StatusBadRequest)
	}

	res = h.request(t, http.MethodPut, "/api/v1/auth/me/perfil", seed.Token, map[string]any{"avatar": ""})
	requireStatus(t, res, http.StatusOK)
	decodeResponse(t, res, &p)
	if p.Avatar != nil {
		t.Fatal("la foto debía quitarse")
	}
}
