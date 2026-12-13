package apitest

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"

	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

// rucNuevo genera un RUC válido (dígito verificador incluido) distinto del
// usado por el seed.
func rucNuevo() string {
	base := fmt.Sprintf("20%08d", time.Now().UnixNano()%100000000)
	factores := []int{5, 4, 3, 2, 7, 6, 5, 4, 3, 2}
	suma := 0
	for i := 0; i < 10; i++ {
		suma += int(base[i]-'0') * factores[i]
	}
	dig := 11 - suma%11
	if dig == 10 {
		dig = 0
	} else if dig == 11 {
		dig = 1
	}
	return base + strconv.Itoa(dig)
}

// verificarCorreoSolicitud simula el clic en el enlace del correo: fija un
// token conocido (el real solo viaja por correo) y lo confirma por la API.
func verificarCorreoSolicitud(t *testing.T, h *harness, solicitudID string) {
	t.Helper()
	token := fmt.Sprintf("token-prueba-%d", time.Now().UnixNano())
	if _, err := h.pool.Exec(context.Background(), `
		UPDATE solicitudes_acceso SET verificacion_token_hash = $2 WHERE id = $1`,
		solicitudID, platformauth.HashAPIKey(token)); err != nil {
		t.Fatalf("fijar token: %v", err)
	}
	res := h.request(t, http.MethodPost, "/api/v1/solicitudes-acceso/verificar", "", map[string]any{"token": "otro"})
	requireStatus(t, res, http.StatusBadRequest)
	res = h.request(t, http.MethodPost, "/api/v1/solicitudes-acceso/verificar", "", map[string]any{"token": token})
	requireStatus(t, res, http.StatusOK)
	// El enlace es de un solo uso.
	res = h.request(t, http.MethodPost, "/api/v1/solicitudes-acceso/verificar", "", map[string]any{"token": token})
	requireStatus(t, res, http.StatusBadRequest)
}

func TestAPI_Plataforma_SolicitudAprobadaCreaTenant(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	platform := h.SeedPlatformAdmin(t)
	superToken, status := h.login(t, platform.Email, platform.Password)
	if status != http.StatusOK {
		t.Fatalf("login superadmin: %d", status)
	}

	// El superadmin de plataforma no tiene empresa ni entra a rutas de tenant.
	var mePlatform struct {
		Rol     string `json:"rol"`
		Empresa any    `json:"empresa"`
	}
	res := h.request(t, http.MethodGet, "/api/v1/auth/me", superToken, nil)
	requireStatus(t, res, http.StatusOK)
	decodeResponse(t, res, &mePlatform)
	if mePlatform.Rol != "superadmin" || mePlatform.Empresa != nil {
		t.Fatalf("me plataforma=%+v", mePlatform)
	}
	for _, ruta := range []string{"/api/v1/usuarios", "/api/v1/api-keys", "/api/v1/comprobantes"} {
		res = h.request(t, http.MethodGet, ruta, superToken, nil)
		requireStatus(t, res, http.StatusForbidden)
	}

	ruc := rucNuevo()
	email := fmt.Sprintf("nuevo-%d@empresa.test", time.Now().UnixNano())

	res = h.request(t, http.MethodPost, "/api/v1/solicitudes-acceso", "", map[string]any{
		"ruc": ruc, "razon_social": "Ecommerce Externo SAC",
		"admin_nombre": "Ana Externo", "admin_email": email, "acepta_privacidad": true,
	})
	requireStatus(t, res, http.StatusCreated)
	var solicitud struct {
		ID     string `json:"id"`
		Estado string `json:"estado"`
	}
	decodeResponse(t, res, &solicitud)
	if solicitud.ID == "" || solicitud.Estado != "pendiente" {
		t.Fatalf("solicitud=%+v", solicitud)
	}

	// Un administrador normal no entra a plataforma.
	res = h.request(t, http.MethodGet, "/api/v1/plataforma/solicitudes", seed.Token, nil)
	requireStatus(t, res, http.StatusForbidden)

	// El superadmin sí lista y aprueba.
	res = h.request(t, http.MethodGet, "/api/v1/plataforma/solicitudes?estado=pendiente", superToken, nil)
	requireStatus(t, res, http.StatusOK)

	// Sin confirmar el correo no se puede aprobar.
	res = h.request(t, http.MethodPost,
		fmt.Sprintf("/api/v1/plataforma/solicitudes/%s/aprobar", solicitud.ID), superToken, nil)
	requireStatus(t, res, http.StatusConflict)
	verificarCorreoSolicitud(t, h, solicitud.ID)

	res = h.request(t, http.MethodPost,
		fmt.Sprintf("/api/v1/plataforma/solicitudes/%s/aprobar", solicitud.ID), superToken, nil)
	requireStatus(t, res, http.StatusOK)
	var creds plataformadomain.Credenciales
	decodeResponse(t, res, &creds)
	if creds.AdminEmail != email || creds.AdminPassword == "" || creds.RUC != ruc {
		t.Fatalf("credenciales=%+v", creds)
	}

	// La aprobación no crea API keys: las crea el desarrollador del tenant.
	var keys int
	if err := h.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM api_keys WHERE empresa_id = $1`, creds.EmpresaID).Scan(&keys); err != nil {
		t.Fatalf("contar api keys: %v", err)
	}
	if keys != 0 {
		t.Fatalf("api_keys=%d want 0", keys)
	}

	// El admin provisionado puede iniciar sesión y ver su propia empresa.
	token, status := h.login(t, email, creds.AdminPassword)
	if status != http.StatusOK {
		t.Fatalf("login del admin provisionado: %d", status)
	}
	res = h.request(t, http.MethodGet, "/api/v1/auth/me", token, nil)
	requireStatus(t, res, http.StatusOK)
	var me struct {
		Rol     string `json:"rol"`
		Empresa struct {
			RUC string `json:"ruc"`
		} `json:"empresa"`
	}
	decodeResponse(t, res, &me)
	if me.Rol != "administrador" || me.Empresa.RUC != ruc {
		t.Fatalf("me=%+v", me)
	}

	// El admin no gestiona keys ni consumo.
	for _, ruta := range []string{"/api/v1/api-keys", "/api/v1/developers/usage"} {
		res = h.request(t, http.MethodGet, ruta, token, nil)
		requireStatus(t, res, http.StatusForbidden)
	}

	// El admin crea un developer, y el developer crea la API key.
	devEmail := fmt.Sprintf("dev-%d@empresa.test", time.Now().UnixNano())
	res = h.request(t, http.MethodPost, "/api/v1/usuarios", token, map[string]any{
		"email": devEmail, "password": "Dev12345!", "nombre": "Dev Tenant", "rol": "desarrollador",
	})
	requireStatus(t, res, http.StatusCreated)

	devToken, status := h.login(t, devEmail, "Dev12345!")
	if status != http.StatusOK {
		t.Fatalf("login del developer: %d", status)
	}
	res = h.requestWithHeaders(t, http.MethodPost, "/api/v1/api-keys", devToken, map[string]any{
		"nombre": "ecommerce", "scopes": []string{"catalogo:read"},
		"rate_limit_per_min": 60, "daily_request_limit": 1000,
	}, nil)
	requireStatus(t, res, http.StatusCreated)
	var creada struct {
		Key string `json:"key"`
	}
	decodeResponse(t, res, &creada)
	if creada.Key == "" {
		t.Fatal("la key creada no se devolvió")
	}

	res = h.request(t, http.MethodGet, "/api/v1/api-keys", devToken, nil)
	requireStatus(t, res, http.StatusOK)
	var lista []struct {
		CreadoPorEmail string `json:"creado_por_email"`
	}
	decodeResponse(t, res, &lista)
	if len(lista) != 1 || lista[0].CreadoPorEmail != devEmail {
		t.Fatalf("lista=%+v", lista)
	}

	res = h.requestWithHeaders(t, http.MethodGet, "/api/v1/productos", "", nil,
		map[string]string{"X-API-Key": creada.Key})
	requireStatus(t, res, http.StatusOK)

	// Aprobar dos veces no duplica el tenant.
	res = h.request(t, http.MethodPost,
		fmt.Sprintf("/api/v1/plataforma/solicitudes/%s/aprobar", solicitud.ID), superToken, nil)
	requireStatus(t, res, http.StatusConflict)

	// Perfil y contraseña de la cuenta de plataforma.
	res = h.request(t, http.MethodPatch, "/api/v1/auth/me", superToken, map[string]any{"nombre": "Super E2E"})
	requireStatus(t, res, http.StatusOK)
	var perfil struct {
		Nombre string `json:"nombre"`
	}
	decodeResponse(t, res, &perfil)
	if perfil.Nombre != "Super E2E" {
		t.Fatalf("perfil=%+v", perfil)
	}

	res = h.request(t, http.MethodPost, "/api/v1/auth/password", superToken, map[string]any{
		"password_actual": platform.Password, "password_nueva": "Nueva123!",
	})
	requireStatus(t, res, http.StatusOK)
	if _, status := h.login(t, platform.Email, platform.Password); status != http.StatusUnauthorized {
		t.Fatalf("login con password vieja=%d want 401", status)
	}
	if _, status := h.login(t, platform.Email, "Nueva123!"); status != http.StatusOK {
		t.Fatalf("login con password nueva=%d want 200", status)
	}
}
