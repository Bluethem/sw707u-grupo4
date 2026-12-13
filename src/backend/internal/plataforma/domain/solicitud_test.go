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

func TestClasificarRUC(t *testing.T) {
	casos := map[[2]string]plataformadomain.Categoria{
		{"20100070970", ""}:                            plataformadomain.CategoriaPersonaJuridica,
		{"10999900017", "PERSONA NATURAL CON NEGOCIO"}: plataformadomain.CategoriaPersonaNaturalConNegocio,
		{"10999900025", "PERSONA NATURAL SIN NEGOCIO"}: plataformadomain.CategoriaPersonaNaturalSinNegocio,
		{"10999900025", ""}:                            plataformadomain.CategoriaPersonaNaturalSinDeterminar,
		{"15999900010", "SUCESION INDIVISA"}:           plataformadomain.CategoriaOtro,
	}
	for in, want := range casos {
		if got := plataformadomain.ClasificarRUC(in[0], in[1]); got != want {
			t.Fatalf("ClasificarRUC(%v)=%s want %s", in, got, want)
		}
	}
	v := plataformadomain.VerificacionRUC{Encontrado: true, Estado: "ACTIVO", Condicion: "HABIDO",
		Categoria: plataformadomain.CategoriaPersonaNaturalSinNegocio}
	if v.Apta() {
		t.Fatal("una persona natural sin negocio no es apta para facturar")
	}
}
