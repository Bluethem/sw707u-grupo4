package apitest

// Bitácora de auditoría: quién cambió qué en usuarios, cuentas y empresa,
// y los intentos de inicio de sesión.

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type eventoJSON struct {
	ID        int64  `json:"id"`
	CreadoEn  string `json:"creado_en"`
	Accion    string `json:"accion"`
	RecursoID string `json:"recurso_id"`
	Actor     struct {
		ID     string `json:"id"`
		Nombre string `json:"nombre"`
		Email  string `json:"email"`
	} `json:"actor"`
	Detalle map[string]any `json:"detalle"`
}

type bitacoraJSON struct {
	Items []eventoJSON `json:"items"`
	Total int          `json:"total"`
}

func leerBitacora(t *testing.T, h *harness, token, query string) (bitacoraJSON, string) {
	t.Helper()
	res := h.request(t, http.MethodGet, "/api/v1/auditoria"+query, token, nil)
	requireStatus(t, res, http.StatusOK)
	crudo, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatalf("leer bitacora: %v", err)
	}
	var b bitacoraJSON
	if err := json.Unmarshal(crudo, &b); err != nil {
		t.Fatalf("decodificar bitacora: %v; body=%s", err, crudo)
	}
	return b, string(crudo)
}

func acciones(b bitacoraJSON) []string {
	out := make([]string, 0, len(b.Items))
	for _, e := range b.Items {
		out = append(out, e.Accion)
	}
	return out
}

func TestAPI_Auditoria_RegistraCambios(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)

	cajero := h.crearUsuarioAPI(t, seed.Token, map[string]any{
		"email": "caja@empresa.test", "password": "Cajero123!", "nombre": "Caja", "rol": "cajero",
	})
	tokenCajero, _ := h.login(t, "caja@empresa.test", "Cajero123!")
	if _, st := h.login(t, "caja@empresa.test", "equivocada"); st != http.StatusUnauthorized {
		t.Fatalf("login fallido: status %d", st)
	}
	res := h.request(t, http.MethodPost, "/api/v1/auth/password", tokenCajero, map[string]any{
		"password_actual": "Cajero123!", "password_nueva": "Cajero456!",
	})
	requireStatus(t, res, http.StatusOK)
	res.Body.Close()
	if st := patchUsuario(t, h, seed.Token, map[string]any{"id": cajero.ID, "rol": "administrador", "nombre": "Caja Jefe"}); st != http.StatusOK {
		t.Fatalf("promover: %d", st)
	}
	if st := patchUsuario(t, h, seed.Token, map[string]any{"id": cajero.ID, "password": "Temporal99"}); st != http.StatusOK {
		t.Fatalf("restablecer: %d", st)
	}
	if st := patchUsuario(t, h, seed.Token, map[string]any{"id": cajero.ID, "activo": false}); st != http.StatusOK {
		t.Fatalf("desactivar: %d", st)
	}
	if status, msg := patchEmpresa(t, h, seed.Token, map[string]any{"razon_social": "Empresa Nueva SAC"}); status != http.StatusOK {
		t.Fatalf("empresa: %d %s", status, msg)
	}
	// Un cambio rechazado no deja rastro como si se hubiera hecho.
	if status, _ := patchEmpresa(t, h, seed.Token, map[string]any{"activa": false}); status != http.StatusConflict {
		t.Fatalf("desactivar empresa: %d", status)
	}

	b, crudo := leerBitacora(t, h, seed.Token, "")
	// Más reciente primero.
	quiere := []string{
		"empresa.actualizada",
		"usuario.desactivado",
		"usuario.password_restablecida",
		"usuario.actualizado",
		"cuenta.password_cambiada",
		"auth.login_fallido",
		"auth.login",
		"usuario.creado", // el cajero, creado por el admin
		"usuario.creado", // el admin del seed, creado por un proceso interno (sin actor)
	}
	if got := acciones(b); strings.Join(got, ",") != strings.Join(quiere, ",") {
		t.Fatalf("acciones:\n got %v\nwant %v", got, quiere)
	}
	if b.Total != len(quiere) {
		t.Fatalf("total = %d, want %d", b.Total, len(quiere))
	}
	if strings.Contains(crudo, "$2a$") || strings.Contains(crudo, "Temporal99") || strings.Contains(crudo, "Cajero456!") {
		t.Fatalf("la bitacora no debe exponer contraseñas ni hashes: %s", crudo)
	}

	if c := b.Items[7]; c.Actor.ID != seed.AdminID || c.RecursoID != cajero.ID || c.Detalle["rol"] != "cajero" {
		t.Fatalf("creacion del cajero: %+v", c)
	}
	if c := b.Items[8]; c.Actor.ID != "" || c.RecursoID != seed.AdminID {
		t.Fatalf("creacion interna del admin: %+v", c)
	}

	porAccion := map[string]eventoJSON{}
	for _, e := range b.Items {
		porAccion[e.Accion] = e
	}
	act := porAccion["usuario.actualizado"]
	if act.Actor.ID != seed.AdminID || act.Actor.Email != seed.AdminEmail || act.RecursoID != cajero.ID {
		t.Fatalf("actor/recurso de usuario.actualizado: %+v", act)
	}
	cambios, _ := act.Detalle["cambios"].(map[string]any)
	rol, _ := cambios["rol"].(map[string]any)
	if rol["antes"] != "cajero" || rol["despues"] != "administrador" {
		t.Fatalf("cambio de rol no registrado: %+v", act.Detalle)
	}
	if _, ok := cambios["nombre"]; !ok {
		t.Fatalf("cambio de nombre no registrado: %+v", act.Detalle)
	}
	if act.Detalle["email"] != "caja@empresa.test" {
		t.Fatalf("el detalle debe decir sobre quien: %+v", act.Detalle)
	}
	if e := porAccion["cuenta.password_cambiada"]; e.Actor.ID != cajero.ID {
		t.Fatalf("el cambio de contraseña propio lo hace el propio usuario: %+v", e)
	}
	if e := porAccion["auth.login_fallido"]; e.Actor.ID != cajero.ID || e.Detalle["motivo"] == nil {
		t.Fatalf("login fallido: %+v", e)
	}
	emp := porAccion["empresa.actualizada"]
	cambiosEmp, _ := emp.Detalle["cambios"].(map[string]any)
	razon, _ := cambiosEmp["razon_social"].(map[string]any)
	if razon["antes"] != "Empresa API SAC" || razon["despues"] != "Empresa Nueva SAC" {
		t.Fatalf("cambio de empresa: %+v", emp.Detalle)
	}

	// Filtro por acción y paginación.
	f, _ := leerBitacora(t, h, seed.Token, "?accion=auth.login_fallido")
	if f.Total != 1 || len(f.Items) != 1 {
		t.Fatalf("filtro por accion: %+v", f)
	}
	p, _ := leerBitacora(t, h, seed.Token, "?limit=3&offset=3")
	if len(p.Items) != 3 || p.Items[0].Accion != quiere[3] || p.Total != len(quiere) {
		t.Fatalf("paginacion: %v (total %d)", acciones(p), p.Total)
	}
}

func TestAPI_Auditoria_SoloAdminYPorEmpresa(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	h.crearUsuarioAPI(t, seed.Token, map[string]any{
		"email": "caja@empresa.test", "password": "Cajero123!", "nombre": "Caja", "rol": "cajero",
	})
	cajero, _ := h.login(t, "caja@empresa.test", "Cajero123!")
	res := h.request(t, http.MethodGet, "/api/v1/auditoria", cajero, nil)
	requireStatus(t, res, http.StatusForbidden)
	res.Body.Close()

	tokenB := h.SeedOtraEmpresaAdmin(t)
	b, crudo := leerBitacora(t, h, tokenB, "")
	// B solo ve la creación de su propio administrador.
	if b.Total != 1 || b.Items[0].Detalle["email"] != "admin@empresa-b.test" {
		t.Fatalf("la empresa B solo debe ver sus eventos: %v", acciones(b))
	}
	if strings.Contains(crudo, "empresa.test\"") || strings.Contains(crudo, seed.AdminID) {
		t.Fatalf("la empresa B ve datos de A: %s", crudo)
	}

	res = h.request(t, http.MethodGet, "/api/v1/auditoria?limit=abc", seed.Token, nil)
	requireStatus(t, res, http.StatusBadRequest)
	res.Body.Close()
}
