package apitest

// Reglas nuevas de la gestión de usuarios (CU-02), escritas antes del código
// (TDD). Ninguna existía en la versión caracterizada.

import (
	"context"
	"net/http"
	"sync"
	"testing"
)

func patchUsuario(t *testing.T, h *harness, token string, body map[string]any) int {
	t.Helper()
	res := h.request(t, http.MethodPatch, "/api/v1/usuarios", token, body)
	defer res.Body.Close()
	return res.StatusCode
}

// CU-02 E2: la empresa nunca se queda sin un administrador activo.
func TestAPI_Usuarios_NoDejaLaEmpresaSinAdministrador(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)

	if st := patchUsuario(t, h, seed.Token, map[string]any{"id": seed.AdminID, "rol": "cajero"}); st != http.StatusConflict {
		t.Fatalf("degradar al unico admin: status %d, se esperaba 409", st)
	}
	if st := patchUsuario(t, h, seed.Token, map[string]any{"id": seed.AdminID, "activo": false}); st != http.StatusConflict {
		t.Fatalf("desactivar al unico admin: status %d, se esperaba 409", st)
	}

	// Con un segundo administrador sí se puede degradar al primero.
	otro := h.crearUsuarioAPI(t, seed.Token, map[string]any{
		"email": "admin2@empresa.test", "password": "Admin2345!", "nombre": "Admin 2", "rol": "administrador",
	})
	if st := patchUsuario(t, h, seed.Token, map[string]any{"id": otro.ID, "rol": "cajero"}); st != http.StatusOK {
		t.Fatalf("degradar a un admin habiendo otro: status %d", st)
	}
}

// Nadie puede desactivarse a sí mismo (perdería el acceso en el acto).
func TestAPI_Usuarios_NoPuedeDesactivarseASiMismo(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	h.crearUsuarioAPI(t, seed.Token, map[string]any{
		"email": "admin2@empresa.test", "password": "Admin2345!", "nombre": "Admin 2", "rol": "administrador",
	})
	if st := patchUsuario(t, h, seed.Token, map[string]any{"id": seed.AdminID, "activo": false}); st != http.StatusConflict {
		t.Fatalf("auto-desactivacion: status %d, se esperaba 409", st)
	}
}

// Concurrencia: dos administradores se degradan uno al otro al mismo tiempo.
// Sin bloqueo, ambos ven "queda otro admin" y la empresa se queda sin ninguno.
func TestAPI_Usuarios_DegradacionCruzadaConcurrente(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	otro := h.crearUsuarioAPI(t, seed.Token, map[string]any{
		"email": "admin2@empresa.test", "password": "Admin2345!", "nombre": "Admin 2", "rol": "administrador",
	})
	tokenOtro, _ := h.login(t, otro.Email, "Admin2345!")

	for intento := 0; intento < 5; intento++ {
		var wg sync.WaitGroup
		estados := make([]int, 2)
		wg.Add(2)
		go func() { defer wg.Done(); estados[0] = patchUsuario(t, h, seed.Token, map[string]any{"id": otro.ID, "rol": "cajero"}) }()
		go func() { defer wg.Done(); estados[1] = patchUsuario(t, h, tokenOtro, map[string]any{"id": seed.AdminID, "rol": "cajero"}) }()
		wg.Wait()

		var admins int
		if err := h.pool.QueryRow(context.Background(),
			`SELECT count(*) FROM usuarios WHERE empresa_id = $1 AND rol = 'administrador' AND activo`,
			seed.EmpresaID).Scan(&admins); err != nil {
			t.Fatalf("contar admins: %v", err)
		}
		if admins < 1 {
			t.Fatalf("la empresa se quedo sin administrador (estados %v)", estados)
		}
		// Restaurar para el siguiente intento.
		if _, err := h.pool.Exec(context.Background(),
			`UPDATE usuarios SET rol = 'administrador' WHERE empresa_id = $1`, seed.EmpresaID); err != nil {
			t.Fatalf("restaurar: %v", err)
		}
	}
}

// Un token ya emitido deja de servir en cuanto el usuario se desactiva, y un
// cambio de rol se aplica a la sesión abierta sin volver a iniciar sesión.
func TestAPI_Usuarios_SesionAbiertaRespetaEstadoYRol(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	cajero := h.crearUsuarioAPI(t, seed.Token, map[string]any{
		"email": "cajero@empresa.test", "password": "Cajero123!", "nombre": "Cajero", "rol": "cajero",
	})
	token, _ := h.login(t, cajero.Email, "Cajero123!")

	// Promovido a administrador: la misma sesión ya puede listar usuarios.
	if st := patchUsuario(t, h, seed.Token, map[string]any{"id": cajero.ID, "rol": "administrador"}); st != http.StatusOK {
		t.Fatalf("promover: status %d", st)
	}
	res := h.request(t, http.MethodGet, "/api/v1/usuarios", token, nil)
	requireStatus(t, res, http.StatusOK)
	res.Body.Close()

	// Degradado otra vez: pierde el acceso de admin en la misma sesión.
	if st := patchUsuario(t, h, seed.Token, map[string]any{"id": cajero.ID, "rol": "cajero"}); st != http.StatusOK {
		t.Fatalf("degradar: status %d", st)
	}
	res = h.request(t, http.MethodGet, "/api/v1/usuarios", token, nil)
	requireStatus(t, res, http.StatusForbidden)
	res.Body.Close()

	// Desactivado: el token deja de funcionar.
	if st := patchUsuario(t, h, seed.Token, map[string]any{"id": cajero.ID, "activo": false}); st != http.StatusOK {
		t.Fatalf("desactivar: status %d", st)
	}
	res = h.request(t, http.MethodGet, "/api/v1/auth/me", token, nil)
	requireStatus(t, res, http.StatusUnauthorized)
	res.Body.Close()
}
