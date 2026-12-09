package apitest

import (
	"fmt"
	"net/http"
	"testing"
)

func TestAPI_PlataformaEmpresasYUsuarios(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	platform := h.SeedPlatformAdmin(t)
	superToken, status := h.login(t, platform.Email, platform.Password)
	if status != http.StatusOK {
		t.Fatalf("login superadmin: %d", status)
	}

	// Empresas: listar y desactivar/activar.
	res := h.request(t, http.MethodGet, "/api/v1/plataforma/empresas", superToken, nil)
	requireStatus(t, res, http.StatusOK)
	var empresas []struct {
		ID           string `json:"id"`
		RUC          string `json:"ruc"`
		Usuarios     int64  `json:"usuarios"`
		Comprobantes int64  `json:"comprobantes"`
	}
	decodeResponse(t, res, &empresas)
	if len(empresas) != 1 || empresas[0].RUC != "20100070970" || empresas[0].Usuarios < 1 {
		t.Fatalf("empresas=%+v", empresas)
	}

	// El admin del tenant no puede entrar a plataforma.
	res = h.request(t, http.MethodGet, "/api/v1/plataforma/empresas", seed.Token, nil)
	requireStatus(t, res, http.StatusForbidden)

	res = h.request(t, http.MethodPatch,
		fmt.Sprintf("/api/v1/plataforma/empresas/%s", seed.EmpresaID), superToken,
		map[string]any{"activa": false})
	requireStatus(t, res, http.StatusOK)
	if _, status := h.login(t, seed.AdminEmail, seed.AdminPassword); status != http.StatusUnauthorized {
		t.Fatalf("login empresa inactiva=%d want 401", status)
	}
	// Las sesiones abiertas del tenant también se cierran.
	res = h.request(t, http.MethodGet, "/api/v1/auth/me", seed.Token, nil)
	requireStatus(t, res, http.StatusUnauthorized)
	res = h.request(t, http.MethodPatch,
		fmt.Sprintf("/api/v1/plataforma/empresas/%s", seed.EmpresaID), superToken,
		map[string]any{"activa": true})
	requireStatus(t, res, http.StatusOK)

	// Usuarios: listar, desactivar, resetear contraseña.
	res = h.request(t, http.MethodGet,
		"/api/v1/plataforma/usuarios?empresa_id="+seed.EmpresaID, superToken, nil)
	requireStatus(t, res, http.StatusOK)
	var usuarios []struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Rol   string `json:"rol"`
	}
	decodeResponse(t, res, &usuarios)
	if len(usuarios) != 1 || usuarios[0].ID != seed.AdminID {
		t.Fatalf("usuarios=%+v", usuarios)
	}

	res = h.request(t, http.MethodPatch,
		fmt.Sprintf("/api/v1/plataforma/usuarios/%s", seed.AdminID), superToken,
		map[string]any{"activo": false})
	requireStatus(t, res, http.StatusOK)
	if _, status := h.login(t, seed.AdminEmail, seed.AdminPassword); status != http.StatusUnauthorized {
		t.Fatalf("login usuario inactivo=%d want 401", status)
	}
	res = h.request(t, http.MethodPatch,
		fmt.Sprintf("/api/v1/plataforma/usuarios/%s", seed.AdminID), superToken,
		map[string]any{"activo": true})
	requireStatus(t, res, http.StatusOK)

	res = h.request(t, http.MethodPost,
		fmt.Sprintf("/api/v1/plataforma/usuarios/%s/reset-password", seed.AdminID), superToken, nil)
	requireStatus(t, res, http.StatusOK)
	var reset struct {
		Password   string `json:"password_temporal"`
		Invitacion bool   `json:"invitacion_enviada"`
	}
	decodeResponse(t, res, &reset)
	if reset.Password == "" {
		t.Fatal("reset sin password temporal")
	}
	if !reset.Invitacion {
		t.Fatal("se esperaba invitacion encolada")
	}
	if _, status := h.login(t, seed.AdminEmail, reset.Password); status != http.StatusOK {
		t.Fatalf("login con password reseteada=%d want 200", status)
	}

	res = h.request(t, http.MethodGet, "/api/v1/plataforma/auditoria", superToken, nil)
	requireStatus(t, res, http.StatusOK)
	var auditoria []struct {
		Accion     string `json:"accion"`
		ActorEmail string `json:"actor_email"`
	}
	decodeResponse(t, res, &auditoria)
	acciones := map[string]bool{}
	for _, item := range auditoria {
		acciones[item.Accion] = true
		if item.ActorEmail != platform.Email {
			t.Fatalf("actor_email=%q want %q", item.ActorEmail, platform.Email)
		}
	}
	for _, esperada := range []string{"empresa.actualizar", "usuario.actualizar", "usuario.reset_password"} {
		if !acciones[esperada] {
			t.Fatalf("falta auditoria %s: %v", esperada, acciones)
		}
	}
}
