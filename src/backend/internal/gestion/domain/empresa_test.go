package domain_test

import (
	"errors"
	"testing"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
)

func TestValidarCambioEmpresa(t *testing.T) {
	base := domain.Empresa{
		RUC: "20100070970", RazonSocial: "Empresa SAC", DomicilioFiscal: "Lima", Regimen: "general", Activa: true,
	}
	con := func(f func(*domain.Empresa)) domain.Empresa { e := base; f(&e); return e }

	casos := []struct {
		nombre      string
		actual      domain.Empresa
		nueva       domain.Empresa
		comprobante bool
		quiere      error
	}{
		{"sin cambios", base, base, true, nil},
		{"desactivarse", base, con(func(e *domain.Empresa) { e.Activa = false }), false, domain.ErrEmpresaAutoDesactivacion},
		{"cambiar ruc tras emitir", base, con(func(e *domain.Empresa) { e.RUC = "20100070988" }), true, domain.ErrRUCConComprobantes},
		{"cambiar ruc sin emitir", base, con(func(e *domain.Empresa) { e.RUC = "20100070988" }), false, nil},
		{"ruc invalido", base, con(func(e *domain.Empresa) { e.RUC = "123" }), false, domain.ErrInvalido},
		{"domicilio vacio", base, con(func(e *domain.Empresa) { e.DomicilioFiscal = " " }), false, domain.ErrInvalido},
		{"regimen desconocido", base, con(func(e *domain.Empresa) { e.Regimen = "x" }), false, domain.ErrInvalido},
		{"regimen mype", base, con(func(e *domain.Empresa) { e.Regimen = "mype" }), true, nil},
		{"regimen antiguo vacio sin tocarlo", con(func(e *domain.Empresa) { e.Regimen = "" }), con(func(e *domain.Empresa) { e.Regimen = ""; e.RazonSocial = "Otra SAC" }), true, nil},
		{"cambiar razon social tras emitir", base, con(func(e *domain.Empresa) { e.RazonSocial = "Otra SAC" }), true, nil},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			err := domain.ValidarCambioEmpresa(c.actual, c.nueva, c.comprobante)
			if c.quiere == nil && err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if c.quiere != nil && !errors.Is(err, c.quiere) {
				t.Fatalf("se esperaba %v, se obtuvo %v", c.quiere, err)
			}
		})
	}
}
