package auth_test

import (
	"testing"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

func TestAllow_RolesPortal(t *testing.T) {
	if !platformauth.Allow(platformauth.RolDesarrollador, platformauth.ActionGestionarAPIKeys) {
		t.Fatal("desarrollador debe gestionar sus API keys")
	}
	if platformauth.Allow(platformauth.RolAdministrador, platformauth.ActionGestionarAPIKeys) {
		t.Fatal("administrador no gestiona API keys")
	}
	if platformauth.Allow(platformauth.RolCajero, platformauth.ActionGestionarAPIKeys) {
		t.Fatal("cajero no gestiona API keys")
	}
	if platformauth.Allow(platformauth.RolSuperadmin, platformauth.ActionGestionarUsuarios) {
		t.Fatal("superadmin ya no opera tenants")
	}
}

func TestRequireAdmin_Tenant(t *testing.T) {
	if err := platformauth.RequireAdmin(platformauth.RolAdministrador); err != nil {
		t.Fatalf("admin: %v", err)
	}
	if err := platformauth.RequireAdmin(platformauth.RolSuperadmin); err == nil {
		t.Fatal("superadmin no debe pasar RequireAdmin")
	}
	if err := platformauth.RequireAdmin(platformauth.RolDesarrollador); err == nil {
		t.Fatal("desarrollador no debe pasar RequireAdmin")
	}
}

func TestEsRoles(t *testing.T) {
	casos := []struct {
		rol                      string
		tenant, desarrollo, docs bool
	}{
		{platformauth.RolAdministrador, true, false, true},
		{platformauth.RolCajero, false, false, false},
		{platformauth.RolDesarrollador, false, true, true},
		{platformauth.RolSuperadmin, false, false, false},
	}
	for _, caso := range casos {
		if got := platformauth.EsRolTenant(caso.rol); got != caso.tenant {
			t.Errorf("%s EsRolTenant=%v", caso.rol, got)
		}
		if got := platformauth.EsRolDesarrollo(caso.rol); got != caso.desarrollo {
			t.Errorf("%s EsRolDesarrollo=%v", caso.rol, got)
		}
		if got := platformauth.EsRolDocs(caso.rol); got != caso.docs {
			t.Errorf("%s EsRolDocs=%v", caso.rol, got)
		}
	}
}
