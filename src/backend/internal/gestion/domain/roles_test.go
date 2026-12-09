package domain_test

import (
	"testing"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
)

func TestValidarRol_PortalDesarrolladores(t *testing.T) {
	validos := []domain.Rol{
		domain.RolAdministrador,
		domain.RolCajero,
		domain.RolDesarrollador,
	}
	for _, rol := range validos {
		if err := domain.ValidarRol(rol); err != nil {
			t.Fatalf("rol %q debe ser valido: %v", rol, err)
		}
	}
	if err := domain.ValidarRol(domain.Rol("gerente")); err == nil {
		t.Fatal("rol desconocido debe fallar")
	}
	if err := domain.ValidarRol(domain.Rol("superadmin")); err == nil {
		t.Fatal("superadmin ya no es un rol de tenant")
	}
}
