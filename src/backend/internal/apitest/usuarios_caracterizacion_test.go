package apitest

// Pruebas de caracterización (semana 14, legacy): congelan el comportamiento
// que la API de usuarios YA tenía antes de refactorizarla (commit 03eeecd).
// No describen lo que "debería" hacer, sino lo que hace. Deben seguir en verde
// después de extraer el código de usuarios de gestion/app/service.go y de
// httpapi/api.go; si una cambia, el refactor alteró el contrato externo.

import (
	"net/http"
	"testing"
)

type usuarioJSON struct {
	ID           string `json:"id"`
	EmpresaID    string `json:"empresa_id"`
	Email        string `json:"email"`
	Nombre       string `json:"nombre"`
	Rol          string `json:"rol"`
	Activo       bool   `json:"activo"`
	CreadoEn     string `json:"creado_en"`
	PasswordHash string `json:"password_hash"`
}

func (h *harness) login(t *testing.T, email, password string) (string, int) {
	t.Helper()
	res := h.request(t, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"email": email, "password": password,
	})
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return "", res.StatusCode
	}
	var body struct {
		Token string `json:"token"`
	}
	decodeResponse(t, res, &body)
	return body.Token, http.StatusOK
}

func (h *harness) crearUsuarioAPI(t *testing.T, token string, body map[string]any) usuarioJSON {
	t.Helper()
	res := h.request(t, http.MethodPost, "/api/v1/usuarios", token, body)
	requireStatus(t, res, http.StatusCreated)
	var u usuarioJSON
	decodeResponse(t, res, &u)
	return u
}

func TestAPI_Usuarios_Caracterizacion_Crear(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)

	t.Run("normaliza email y nombre, activo y sin hash", func(t *testing.T) {
		u := h.crearUsuarioAPI(t, seed.Token, map[string]any{
			"email": "  Cajera.Uno@Empresa.TEST ", "password": "Cajero123!",
			"nombre": "  Ana Quispe  ", "rol": "cajero",
		})
		if u.ID == "" || u.EmpresaID != seed.EmpresaID || u.Email != "cajera.uno@empresa.test" ||
			u.Nombre != "Ana Quispe" || u.Rol != "cajero" || !u.Activo || u.CreadoEn == "" {
			t.Fatalf("usuario creado inesperado: %+v", u)
		}
		if u.PasswordHash != "" {
			t.Fatal("la respuesta no debe exponer el hash de la contraseña")
		}
	})

	casos := []struct {
		nombre string
		body   map[string]any
		status int
	}{
		{"email duplicado", map[string]any{"email": "cajera.uno@empresa.test", "password": "Cajero123!", "nombre": "x", "rol": "cajero"}, http.StatusConflict},
		{"email invalido", map[string]any{"email": "no-es-email", "password": "Cajero123!", "nombre": "x", "rol": "cajero"}, http.StatusBadRequest},
		{"rol invalido", map[string]any{"email": "a@b.test", "password": "Cajero123!", "nombre": "x", "rol": "gerente"}, http.StatusBadRequest},
		{"password corta", map[string]any{"email": "a@b.test", "password": "1234567", "nombre": "x", "rol": "cajero"}, http.StatusBadRequest},
		{"campo desconocido", map[string]any{"email": "a@b.test", "password": "Cajero123!", "rol": "cajero", "activo": false}, http.StatusBadRequest},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			res := h.request(t, http.MethodPost, "/api/v1/usuarios", seed.Token, c.body)
			requireStatus(t, res, c.status)
			res.Body.Close()
		})
	}
}

func TestAPI_Usuarios_Caracterizacion_ListarYActualizar(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	cajero := h.crearUsuarioAPI(t, seed.Token, map[string]any{
		"email": "cajero@empresa.test", "password": "Cajero123!", "nombre": "Cajero", "rol": "cajero",
	})

	t.Run("lista en orden de creacion", func(t *testing.T) {
		res := h.request(t, http.MethodGet, "/api/v1/usuarios", seed.Token, nil)
		requireStatus(t, res, http.StatusOK)
		var lista []usuarioJSON
		decodeResponse(t, res, &lista)
		if len(lista) != 2 || lista[0].ID != seed.AdminID || lista[1].ID != cajero.ID {
			t.Fatalf("lista inesperada: %+v", lista)
		}
	})

	t.Run("patch sin id es 400", func(t *testing.T) {
		res := h.request(t, http.MethodPatch, "/api/v1/usuarios", seed.Token, map[string]any{"nombre": "x"})
		requireStatus(t, res, http.StatusBadRequest)
		res.Body.Close()
	})

	t.Run("patch de id inexistente es 404", func(t *testing.T) {
		res := h.request(t, http.MethodPatch, "/api/v1/usuarios", seed.Token, map[string]any{"id": "no-existe", "nombre": "x"})
		requireStatus(t, res, http.StatusNotFound)
		res.Body.Close()
	})

	t.Run("patch parcial cambia solo lo enviado", func(t *testing.T) {
		res := h.request(t, http.MethodPatch, "/api/v1/usuarios", seed.Token, map[string]any{
			"id": cajero.ID, "nombre": "  Cajero Renombrado ",
		})
		requireStatus(t, res, http.StatusOK)
		var u usuarioJSON
		decodeResponse(t, res, &u)
		if u.Nombre != "Cajero Renombrado" || u.Email != cajero.Email || u.Rol != "cajero" || !u.Activo {
			t.Fatalf("patch parcial inesperado: %+v", u)
		}
	})

	t.Run("cambio de password", func(t *testing.T) {
		res := h.request(t, http.MethodPatch, "/api/v1/usuarios", seed.Token, map[string]any{
			"id": cajero.ID, "password": "NuevaClave456",
		})
		requireStatus(t, res, http.StatusOK)
		res.Body.Close()
		if _, st := h.login(t, cajero.Email, "Cajero123!"); st != http.StatusUnauthorized {
			t.Fatalf("la contraseña anterior deberia fallar, status %d", st)
		}
		if _, st := h.login(t, cajero.Email, "NuevaClave456"); st != http.StatusOK {
			t.Fatalf("la contraseña nueva deberia funcionar, status %d", st)
		}
	})

	t.Run("desactivar impide el login", func(t *testing.T) {
		res := h.request(t, http.MethodPatch, "/api/v1/usuarios", seed.Token, map[string]any{
			"id": cajero.ID, "activo": false,
		})
		requireStatus(t, res, http.StatusOK)
		res.Body.Close()
		if _, st := h.login(t, cajero.Email, "NuevaClave456"); st != http.StatusUnauthorized {
			t.Fatalf("usuario inactivo no deberia iniciar sesion, status %d", st)
		}
	})
}

func TestAPI_Usuarios_Caracterizacion_RBACYTenant(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	h.crearUsuarioAPI(t, seed.Token, map[string]any{
		"email": "cajero@empresa.test", "password": "Cajero123!", "nombre": "Cajero", "rol": "cajero",
	})
	cajeroToken, _ := h.login(t, "cajero@empresa.test", "Cajero123!")

	cajeroPide := map[string]map[string]any{
		http.MethodGet:   nil,
		http.MethodPost:  {"email": "x@empresa.test", "password": "Cajero123!", "rol": "administrador"},
		http.MethodPatch: {"id": seed.AdminID, "activo": false},
	}
	for metodo, body := range cajeroPide {
		res := h.request(t, metodo, "/api/v1/usuarios", cajeroToken, body)
		requireStatus(t, res, http.StatusForbidden)
		res.Body.Close()
	}

	tokenB := h.SeedOtraEmpresaAdmin(t)
	res := h.request(t, http.MethodPatch, "/api/v1/usuarios", tokenB, map[string]any{"id": seed.AdminID, "activo": false})
	requireStatus(t, res, http.StatusNotFound)
	res.Body.Close()
}
