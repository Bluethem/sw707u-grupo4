package domain_test

import (
	"testing"

	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
)

func TestNuevaSolicitud_Validar(t *testing.T) {
	valida := plataformadomain.NuevaSolicitud{
		RUC: "20100070970", RazonSocial: "Ecommerce SAC",
		AdminNombre: "Ana Perez", AdminEmail: "ana@ecommerce.test", AceptaPrivacidad: true,
	}
	if err := valida.Validar(); err != nil {
		t.Fatalf("solicitud valida: %v", err)
	}
	sinConsentimiento := valida
	sinConsentimiento.AceptaPrivacidad = false
	if err := sinConsentimiento.Validar(); err == nil {
		t.Fatal("sin aceptar la política de privacidad debe fallar")
	}

	casos := []struct {
		nombre string
		input  plataformadomain.NuevaSolicitud
	}{
		{"ruc invalido", plataformadomain.NuevaSolicitud{
			RUC: "123", RazonSocial: "X", AdminNombre: "Y", AdminEmail: "ana@ecommerce.test",
		}},
		{"email invalido", plataformadomain.NuevaSolicitud{
			RUC: "20100070970", RazonSocial: "X", AdminNombre: "Y", AdminEmail: "no-es-email",
		}},
		{"campos vacios", plataformadomain.NuevaSolicitud{RUC: "20100070970"}},
	}
	for _, caso := range casos {
		if err := caso.input.Validar(); err == nil {
			t.Fatalf("%s: se esperaba error", caso.nombre)
		}
	}
}

func TestNuevaSolicitud_Normalizar(t *testing.T) {
	got := (plataformadomain.NuevaSolicitud{
		RUC: " 20100070970 ", RazonSocial: " Ecommerce SAC ",
		AdminNombre: " Ana ", AdminEmail: " ANA@Ecommerce.TEST ",
	}).Normalizar()
	if got.AdminEmail != "ana@ecommerce.test" || got.RUC != "20100070970" || got.RazonSocial != "Ecommerce SAC" {
		t.Fatalf("normalizada=%+v", got)
	}
}
