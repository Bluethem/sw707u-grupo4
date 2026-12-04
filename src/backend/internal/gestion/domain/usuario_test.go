package domain_test

import (
	"errors"
	"testing"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
)

func TestValidarCambioUsuario(t *testing.T) {
	admin := domain.Usuario{ID: "a1", Rol: domain.RolAdministrador, Activo: true}
	cajero := domain.Usuario{ID: "c1", Rol: domain.RolCajero, Activo: true}
	con := func(u domain.Usuario, f func(*domain.Usuario)) domain.Usuario { f(&u); return u }

	casos := []struct {
		nombre        string
		actual, nuevo domain.Usuario
		actorID       string
		adminsActivos int
		quiere        error
	}{
		{"degradar al unico admin", admin, con(admin, func(u *domain.Usuario) { u.Rol = domain.RolCajero }), "otro", 1, domain.ErrUltimoAdministrador},
		{"desactivar al unico admin", admin, con(admin, func(u *domain.Usuario) { u.Activo = false }), "otro", 1, domain.ErrUltimoAdministrador},
		{"degradar admin habiendo dos", admin, con(admin, func(u *domain.Usuario) { u.Rol = domain.RolCajero }), "otro", 2, nil},
		{"desactivarse a si mismo", admin, con(admin, func(u *domain.Usuario) { u.Activo = false }), "a1", 2, domain.ErrAutoDesactivacion},
		{"cambiar su propio rol", admin, con(admin, func(u *domain.Usuario) { u.Rol = domain.RolCajero }), "a1", 2, domain.ErrCambioRolPropio},
		{"renombrarse a si mismo", admin, con(admin, func(u *domain.Usuario) { u.Nombre = "Nuevo" }), "a1", 1, nil},
		{"desactivar cajero", cajero, con(cajero, func(u *domain.Usuario) { u.Activo = false }), "a1", 1, nil},
		{"promover cajero", cajero, con(cajero, func(u *domain.Usuario) { u.Rol = domain.RolAdministrador }), "a1", 1, nil},
		{"reactivar admin inactivo", con(admin, func(u *domain.Usuario) { u.Activo = false }), admin, "otro", 1, nil},
		{"sin actor (proceso interno) sigue protegiendo al ultimo admin", admin, con(admin, func(u *domain.Usuario) { u.Activo = false }), "", 1, domain.ErrUltimoAdministrador},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			err := domain.ValidarCambioUsuario(c.actual, c.nuevo, c.actorID, c.adminsActivos)
			if c.quiere == nil && err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if c.quiere != nil {
				if !errors.Is(err, c.quiere) {
					t.Fatalf("se esperaba %v, se obtuvo %v", c.quiere, err)
				}
				if !errors.Is(err, domain.ErrNoPermitido) {
					t.Fatalf("las reglas deben envolver ErrNoPermitido para mapearse a 409: %v", err)
				}
			}
		})
	}
}
