package apitest

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

var (
	reCodigo = regexp.MustCompile(`\b(\d{6})\b`)
	reEnlace = regexp.MustCompile(`/restablecer-password/([0-9a-f]{64})`)
)

// ultimoCorreo devuelve el texto del último correo encolado para un destino
// con ese asunto.
func (h *harness) ultimoCorreo(t *testing.T, email, asunto string) string {
	t.Helper()
	var text string
	if err := h.pool.QueryRow(context.Background(), `
		SELECT text FROM email_outbox WHERE to_email = $1 AND subject LIKE $2
		ORDER BY creado_en DESC LIMIT 1`, email, "%"+asunto+"%").Scan(&text); err != nil {
		t.Fatalf("leer correo %q para %s: %v", asunto, email, err)
	}
	return text
}

type verificacionAPI struct {
	VerificacionID string `json:"verificacion_id"`
	Email          string `json:"email"`
}

func (h *harness) pedirCodigoPassword(t *testing.T, token, actual, nueva string) verificacionAPI {
	t.Helper()
	res := h.request(t, http.MethodPost, "/api/v1/auth/password", token, map[string]any{
		"password_actual": actual, "password_nueva": nueva,
	})
	requireStatus(t, res, http.StatusAccepted)
	var v verificacionAPI
	decodeResponse(t, res, &v)
	if v.VerificacionID == "" || !strings.Contains(v.Email, "***@") {
		t.Fatalf("verificación inesperada: %+v", v)
	}
	return v
}

// cambiarPasswordConCodigo pide el código, lo lee del correo y lo confirma.
func (h *harness) cambiarPasswordConCodigo(t *testing.T, token, email, actual, nueva string) *http.Response {
	t.Helper()
	v := h.pedirCodigoPassword(t, token, actual, nueva)
	m := reCodigo.FindStringSubmatch(h.ultimoCorreo(t, email, "código"))
	if m == nil {
		t.Fatal("el correo no trae un código de 6 dígitos")
	}
	return h.request(t, http.MethodPost, "/api/v1/auth/password/confirmar", token, map[string]any{
		"verificacion_id": v.VerificacionID, "codigo": m[1],
	})
}

func TestAPI_Password_CambioRequiereCodigo(t *testing.T) {
	h := newHarness(t)
	email, password := cuentaCajero(t, h)
	token, _ := h.login(t, email, password)

	v := h.pedirCodigoPassword(t, token, password, "NuevaClave1")
	// Sin confirmar, la contraseña no cambia.
	if _, st := h.login(t, email, password); st != http.StatusOK {
		t.Fatalf("la contraseña actual debe seguir sirviendo antes de confirmar: %d", st)
	}
	codigo := reCodigo.FindStringSubmatch(h.ultimoCorreo(t, email, "código"))[1]
	incorrecto := "000000"
	if codigo == incorrecto {
		incorrecto = "111111"
	}
	res := h.request(t, http.MethodPost, "/api/v1/auth/password/confirmar", token, map[string]any{
		"verificacion_id": v.VerificacionID, "codigo": incorrecto,
	})
	requireStatus(t, res, http.StatusBadRequest)

	// Otro usuario no puede usar la verificación ajena.
	otro, otroPass := "otro@empresa.test", "Otro12345!"
	seedAdmin, _ := h.login(t, "admin@empresa.test", "Admin123!")
	h.crearUsuarioAPI(t, seedAdmin, map[string]any{"email": otro, "password": otroPass, "nombre": "Otro", "rol": "cajero"})
	tokenOtro, _ := h.login(t, otro, otroPass)
	requireStatus(t, h.request(t, http.MethodPost, "/api/v1/auth/password/confirmar", tokenOtro, map[string]any{
		"verificacion_id": v.VerificacionID, "codigo": codigo,
	}), http.StatusNotFound)

	res = h.request(t, http.MethodPost, "/api/v1/auth/password/confirmar", token, map[string]any{
		"verificacion_id": v.VerificacionID, "codigo": codigo,
	})
	requireStatus(t, res, http.StatusOK)
	if _, st := h.login(t, email, "NuevaClave1"); st != http.StatusOK {
		t.Fatalf("la contraseña nueva debe servir: %d", st)
	}
	// El código no se reutiliza.
	requireStatus(t, h.request(t, http.MethodPost, "/api/v1/auth/password/confirmar", token, map[string]any{
		"verificacion_id": v.VerificacionID, "codigo": codigo,
	}), http.StatusGone)
	// Llega el aviso de cambio.
	if aviso := h.ultimoCorreo(t, email, "cambió"); !strings.Contains(aviso, "olvide-password") {
		t.Fatalf("aviso sin enlace de recuperación: %q", aviso)
	}
}

func TestAPI_Password_CodigoSeBloqueaTrasIntentos(t *testing.T) {
	h := newHarness(t)
	email, password := cuentaCajero(t, h)
	token, _ := h.login(t, email, password)
	v := h.pedirCodigoPassword(t, token, password, "NuevaClave1")
	codigo := reCodigo.FindStringSubmatch(h.ultimoCorreo(t, email, "código"))[1]
	malo := "000000"
	if codigo == malo {
		malo = "111111"
	}
	for i := 0; i < 4; i++ {
		requireStatus(t, h.request(t, http.MethodPost, "/api/v1/auth/password/confirmar", token, map[string]any{
			"verificacion_id": v.VerificacionID, "codigo": malo,
		}), http.StatusBadRequest)
	}
	requireStatus(t, h.request(t, http.MethodPost, "/api/v1/auth/password/confirmar", token, map[string]any{
		"verificacion_id": v.VerificacionID, "codigo": malo,
	}), http.StatusTooManyRequests)
	// Ni el código correcto sirve tras agotar los intentos.
	requireStatus(t, h.request(t, http.MethodPost, "/api/v1/auth/password/confirmar", token, map[string]any{
		"verificacion_id": v.VerificacionID, "codigo": codigo,
	}), http.StatusTooManyRequests)
	if _, st := h.login(t, email, password); st != http.StatusOK {
		t.Fatalf("la contraseña no debe cambiar: %d", st)
	}
	// Pedir un código nuevo invalida el anterior.
	v2 := h.pedirCodigoPassword(t, token, password, "NuevaClave1")
	if v2.VerificacionID == v.VerificacionID {
		t.Fatal("se esperaba una verificación nueva")
	}
}

func TestAPI_Password_Recuperacion(t *testing.T) {
	h := newHarness(t)
	email, password := cuentaCajero(t, h)
	tokenSesion, _ := h.login(t, email, password)

	// Misma respuesta para un correo registrado y uno que no existe.
	for _, correo := range []string{email, "nadie@empresa.test"} {
		res := h.request(t, http.MethodPost, "/api/v1/publico/password/olvide", "", map[string]any{"email": correo})
		requireStatus(t, res, http.StatusAccepted)
		res.Body.Close()
	}
	var n int
	_ = h.pool.QueryRow(context.Background(), `SELECT count(*) FROM email_outbox WHERE to_email = 'nadie@empresa.test'`).Scan(&n)
	if n != 0 {
		t.Fatal("no debe enviarse correo a una cuenta inexistente")
	}
	m := reEnlace.FindStringSubmatch(h.ultimoCorreo(t, email, "Restablece"))
	if m == nil {
		t.Fatal("el correo no trae el enlace")
	}
	enlace := m[1]
	requireStatus(t, h.request(t, http.MethodGet, "/api/v1/publico/password/restablecer/"+enlace, "", nil), http.StatusOK)
	requireStatus(t, h.request(t, http.MethodGet, "/api/v1/publico/password/restablecer/"+strings.Repeat("a", 64), "", nil), http.StatusNotFound)
	requireStatus(t, h.request(t, http.MethodPost, "/api/v1/publico/password/restablecer", "", map[string]any{
		"token": enlace, "password_nueva": "corta",
	}), http.StatusBadRequest)
	requireStatus(t, h.request(t, http.MethodPost, "/api/v1/publico/password/restablecer", "", map[string]any{
		"token": enlace, "password_nueva": "Recuperada1",
	}), http.StatusOK)

	if got := statusMe(t, h, tokenSesion); got != http.StatusUnauthorized {
		t.Fatalf("todas las sesiones deben cerrarse: %d", got)
	}
	if _, st := h.login(t, email, "Recuperada1"); st != http.StatusOK {
		t.Fatalf("la contraseña recuperada debe servir: %d", st)
	}
	// El enlace es de un solo uso.
	requireStatus(t, h.request(t, http.MethodPost, "/api/v1/publico/password/restablecer", "", map[string]any{
		"token": enlace, "password_nueva": "OtraMas123",
	}), http.StatusNotFound)

	// Máximo 3 enlaces por hora: el cuarto no se envía, pero la respuesta no cambia.
	for i := 0; i < 3; i++ {
		res := h.request(t, http.MethodPost, "/api/v1/publico/password/olvide", "", map[string]any{"email": email})
		requireStatus(t, res, http.StatusAccepted)
		res.Body.Close()
	}
	_ = h.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM email_outbox WHERE to_email = $1 AND subject LIKE '%Restablece%'`, email).Scan(&n)
	if n != 3 {
		t.Fatalf("enlaces enviados = %d; want 3", n)
	}
}

func TestAPI_Password_RecuperacionSuperadmin(t *testing.T) {
	h := newHarness(t)
	super := h.SeedPlatformAdmin(t)
	requireStatus(t, h.request(t, http.MethodPost, "/api/v1/publico/password/olvide", "", map[string]any{"email": super.Email}), http.StatusAccepted)
	enlace := reEnlace.FindStringSubmatch(h.ultimoCorreo(t, super.Email, "Restablece"))[1]
	requireStatus(t, h.request(t, http.MethodPost, "/api/v1/publico/password/restablecer", "", map[string]any{
		"token": enlace, "password_nueva": "SuperNueva1",
	}), http.StatusOK)
	if _, st := h.login(t, super.Email, "SuperNueva1"); st != http.StatusOK {
		t.Fatalf("login superadmin con la nueva: %d", st)
	}
}
