package apitest

// "Mi cuenta": cada usuario (cajero o admin) cambia su contraseña y su nombre.

import (
	"net/http"
	"strings"
	"testing"
)

func cuentaCajero(t *testing.T, h *harness) (email, password string) {
	t.Helper()
	seed := h.SeedEmpresaAdmin(t)
	email, password = "caja@empresa.test", "Cajero123!"
	h.crearUsuarioAPI(t, seed.Token, map[string]any{
		"email": email, "password": password, "nombre": "Caja Uno", "rol": "cajero",
	})
	return email, password
}

func statusMe(t *testing.T, h *harness, token string) int {
	t.Helper()
	res := h.request(t, http.MethodGet, "/api/v1/auth/me", token, nil)
	res.Body.Close()
	return res.StatusCode
}

func TestAPI_Cuenta_CambiarPassword(t *testing.T) {
	h := newHarness(t)
	email, password := cuentaCajero(t, h)
	aqui, _ := h.login(t, email, password)
	otroEquipo, _ := h.login(t, email, password)

	errores := []struct {
		nombre string
		body   map[string]any
		status int
		texto  string
	}{
		{"actual incorrecta", map[string]any{"password_actual": "otra-cosa", "password_nueva": "NuevaClave1"}, http.StatusBadRequest, "actual"},
		{"nueva corta", map[string]any{"password_actual": password, "password_nueva": "corta"}, http.StatusBadRequest, "8"},
		{"nueva igual", map[string]any{"password_actual": password, "password_nueva": password}, http.StatusBadRequest, "distinta"},
		{"campo desconocido", map[string]any{"password_actual": password, "password_nueva": "NuevaClave1", "rol": "administrador"}, http.StatusBadRequest, ""},
	}
	for _, c := range errores {
		res := h.request(t, http.MethodPost, "/api/v1/auth/password", aqui, c.body)
		requireStatus(t, res, c.status)
		var body struct {
			Error string `json:"error"`
		}
		decodeResponse(t, res, &body)
		if !strings.Contains(body.Error, c.texto) {
			t.Fatalf("%s: error %q no menciona %q", c.nombre, body.Error, c.texto)
		}
	}

	res := h.request(t, http.MethodPost, "/api/v1/auth/password", aqui, map[string]any{
		"password_actual": password, "password_nueva": "NuevaClave1",
	})
	requireStatus(t, res, http.StatusOK)
	var resultado struct {
		SesionesCerradas int `json:"sesiones_cerradas"`
	}
	decodeResponse(t, res, &resultado)
	if resultado.SesionesCerradas != 1 {
		t.Fatalf("sesiones_cerradas = %d, se esperaba 1", resultado.SesionesCerradas)
	}

	if got := statusMe(t, h, aqui); got != http.StatusOK {
		t.Fatalf("la sesion desde la que se cambio debe seguir: status %d", got)
	}
	if got := statusMe(t, h, otroEquipo); got != http.StatusUnauthorized {
		t.Fatalf("las demas sesiones deben cerrarse: status %d", got)
	}
	if _, st := h.login(t, email, password); st != http.StatusUnauthorized {
		t.Fatalf("la contraseña vieja ya no debe servir: status %d", st)
	}
	if _, st := h.login(t, email, "NuevaClave1"); st != http.StatusOK {
		t.Fatalf("la contraseña nueva debe servir: status %d", st)
	}
}

func TestAPI_Cuenta_EditarNombre(t *testing.T) {
	h := newHarness(t)
	email, password := cuentaCajero(t, h)
	token, _ := h.login(t, email, password)

	res := h.request(t, http.MethodPatch, "/api/v1/auth/me", token, map[string]any{"nombre": "  Caja Principal  "})
	requireStatus(t, res, http.StatusOK)
	var u usuarioJSON
	decodeResponse(t, res, &u)
	if u.Nombre != "Caja Principal" || u.Rol != "cajero" {
		t.Fatalf("respuesta inesperada: %+v", u)
	}

	for _, body := range []map[string]any{
		{"nombre": "   "},
		{"nombre": "X", "rol": "administrador"}, // no puede subirse el rol por aqui
		{"nombre": "X", "activo": false},
	} {
		res := h.request(t, http.MethodPatch, "/api/v1/auth/me", token, body)
		requireStatus(t, res, http.StatusBadRequest)
		res.Body.Close()
	}
}

func TestAPI_Cuenta_RequiereSesion(t *testing.T) {
	h := newHarness(t)
	for _, r := range []struct{ metodo, ruta string }{
		{http.MethodPost, "/api/v1/auth/password"},
		{http.MethodPatch, "/api/v1/auth/me"},
	} {
		res := h.request(t, r.metodo, r.ruta, "", map[string]any{})
		requireStatus(t, res, http.StatusUnauthorized)
		res.Body.Close()
	}
}

// Si el admin restablece la contraseña de alguien (por olvido o sospecha),
// las sesiones abiertas de esa persona se cierran.
func TestAPI_Usuarios_RestablecerPasswordCierraSesiones(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	cajero := h.crearUsuarioAPI(t, seed.Token, map[string]any{
		"email": "caja@empresa.test", "password": "Cajero123!", "nombre": "Caja", "rol": "cajero",
	})
	token, _ := h.login(t, "caja@empresa.test", "Cajero123!")

	if st := patchUsuario(t, h, seed.Token, map[string]any{"id": cajero.ID, "nombre": "Caja 2"}); st != http.StatusOK {
		t.Fatalf("renombrar: status %d", st)
	}
	if got := statusMe(t, h, token); got != http.StatusOK {
		t.Fatalf("renombrar no debe cerrar sesiones: status %d", got)
	}

	if st := patchUsuario(t, h, seed.Token, map[string]any{"id": cajero.ID, "password": "Temporal99"}); st != http.StatusOK {
		t.Fatalf("restablecer: status %d", st)
	}
	if got := statusMe(t, h, token); got != http.StatusUnauthorized {
		t.Fatalf("tras restablecer la contraseña la sesion debe cerrarse: status %d", got)
	}
	if got := statusMe(t, h, seed.Token); got != http.StatusOK {
		t.Fatalf("la sesion del admin no debe verse afectada: status %d", got)
	}
}
