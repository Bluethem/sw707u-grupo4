package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

func TestPuedeAsignarRol(t *testing.T) {
	casos := []struct {
		actor string
		rol   gestiondomain.Rol
		want  bool
	}{
		{platformauth.RolAdministrador, gestiondomain.RolCajero, true},
		{platformauth.RolAdministrador, gestiondomain.RolDesarrollador, true},
		{platformauth.RolAdministrador, gestiondomain.RolAdministrador, true},
		{platformauth.RolAdministrador, gestiondomain.RolSuperadmin, false},
		{platformauth.RolSuperadmin, gestiondomain.RolSuperadmin, true},
		{platformauth.RolSuperadmin, gestiondomain.RolAdministrador, true},
		{platformauth.RolDesarrollador, gestiondomain.RolCajero, false},
	}
	for _, caso := range casos {
		if got := puedeAsignarRol(caso.actor, caso.rol); got != caso.want {
			t.Errorf("%s asigna %s = %v, want %v", caso.actor, caso.rol, got, caso.want)
		}
	}
}

func TestPuedeGestionarUsuario(t *testing.T) {
	if puedeGestionarUsuario(platformauth.RolAdministrador, gestiondomain.RolSuperadmin) {
		t.Fatal("admin no debe gestionar superadmin")
	}
	if !puedeGestionarUsuario(platformauth.RolAdministrador, gestiondomain.RolDesarrollador) {
		t.Fatal("admin debe gestionar desarrollador")
	}
	if !puedeGestionarUsuario(platformauth.RolSuperadmin, gestiondomain.RolSuperadmin) {
		t.Fatal("superadmin gestiona a cualquiera")
	}
}

func TestCrearUsuario_AdminNoCreaSuperadmin(t *testing.T) {
	api := &API{}
	req := reqWithUser(httptest.NewRequest(http.MethodPost, "/api/v1/usuarios",
		strings.NewReader(`{"email":"x@empresa.test","password":"Clave123!","nombre":"x","rol":"superadmin"}`)), "emp-1")
	rec := httptest.NewRecorder()
	api.crearUsuario(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s want 403", rec.Code, rec.Body.String())
	}
}

func TestCrearUsuario_DesarrolladorNoGestionaUsuarios(t *testing.T) {
	api := &API{}
	req := reqWithRol(httptest.NewRequest(http.MethodPost, "/api/v1/usuarios",
		strings.NewReader(`{"email":"x@empresa.test","password":"Clave123!","nombre":"x","rol":"cajero"}`)),
		"emp-1", platformauth.RolDesarrollador)
	rec := httptest.NewRecorder()
	api.crearUsuario(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s want 403", rec.Code, rec.Body.String())
	}
}
