package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	plataformaapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/app"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

type repoFake struct {
	solicitud  plataformadomain.Solicitud
	creada     *plataformadomain.Solicitud
	provisto   *plataformadomain.ProvisionarParams
	rechazo    *string
	estadoList []plataformadomain.Solicitud
}

func (f *repoFake) Crear(_ context.Context, s plataformadomain.Solicitud) (plataformadomain.Solicitud, error) {
	s.CreadoEn = time.Unix(1000, 0).UTC()
	f.creada = &s
	return s, nil
}

func (f *repoFake) Listar(context.Context, plataformadomain.EstadoSolicitud) ([]plataformadomain.Solicitud, error) {
	return f.estadoList, nil
}

func (f *repoFake) Obtener(context.Context, string) (plataformadomain.Solicitud, error) {
	if f.solicitud.ID == "" {
		return plataformadomain.Solicitud{}, plataformadomain.ErrNoEncontrada
	}
	return f.solicitud, nil
}

func (f *repoFake) Provisionar(_ context.Context, p plataformadomain.ProvisionarParams) error {
	f.provisto = &p
	return nil
}

func (f *repoFake) Rechazar(
	_ context.Context, id, revisadoPor, motivo string, ahora time.Time,
) (plataformadomain.Solicitud, error) {
	f.rechazo = &motivo
	s := f.solicitud
	s.Estado = plataformadomain.SolicitudRechazada
	s.MotivoRechazo = motivo
	s.RevisadoPor = &revisadoPor
	s.RevisadoEn = &ahora
	return s, nil
}

func (f *repoFake) GuardarVerificacionRUC(_ context.Context, _ string, v plataformadomain.VerificacionRUC) (plataformadomain.Solicitud, error) {
	s := f.solicitud
	s.RUCVerificacion = &v
	return s, nil
}

func (f *repoFake) VerificarCorreo(_ context.Context, hash string, ahora time.Time) (plataformadomain.Solicitud, error) {
	if f.creada == nil || f.creada.TokenHash != hash || !ahora.Before(f.creada.TokenExpira) {
		return plataformadomain.Solicitud{}, plataformadomain.ErrTokenVerificacion
	}
	s := *f.creada
	s.EmailVerificadoEn = &ahora
	return s, nil
}

type rucFake struct {
	v   plataformadomain.VerificacionRUC
	err error
}

func (r rucFake) Consultar(context.Context, string) (plataformadomain.VerificacionRUC, error) {
	return r.v, r.err
}

func servicioCon(repo plataformaapp.Repo) *plataformaapp.Service {
	svc := plataformaapp.NewService(repo)
	svc.NewID = func() string { return "id-fijo" }
	svc.NewPassword = func() (string, error) { return "Temporal123!", nil }
	return svc
}

func TestService_CrearNormalizaYValida(t *testing.T) {
	repo := &repoFake{}
	svc := servicioCon(repo)

	got, token, err := svc.Crear(context.Background(), plataformadomain.NuevaSolicitud{
		RUC: "20100070970", RazonSocial: "  Ecommerce SAC ",
		AdminNombre: " Ana ", AdminEmail: " ANA@Ecommerce.TEST ", AceptaPrivacidad: true,
	})
	if err != nil {
		t.Fatalf("Crear: %v", err)
	}
	if token == "" || repo.creada.TokenHash != platformauth.HashAPIKey(token) {
		t.Fatal("debe devolver el token y guardar solo su hash")
	}
	if repo.creada.ConsentimientoEn == nil || repo.creada.PoliticaVersion == "" {
		t.Fatal("debe registrar el consentimiento y la versión de la política")
	}
	if repo.creada.RUCVerificacion == nil || repo.creada.RUCVerificacion.Fuente != "no_configurada" {
		t.Fatalf("sin padrón la verificación debe quedar como no_configurada: %+v", repo.creada.RUCVerificacion)
	}
	if got.ID != "id-fijo" || got.AdminEmail != "ana@ecommerce.test" || got.Estado != plataformadomain.SolicitudPendiente {
		t.Fatalf("solicitud=%+v", got)
	}
	if repo.creada == nil || repo.creada.RazonSocial != "Ecommerce SAC" {
		t.Fatalf("repo.creada=%+v", repo.creada)
	}

	if _, _, err := svc.Crear(context.Background(), plataformadomain.NuevaSolicitud{}); err == nil {
		t.Fatal("solicitud vacia debe fallar")
	}

	if _, err := svc.VerificarCorreo(context.Background(), "token-falso"); !errors.Is(err, plataformadomain.ErrTokenVerificacion) {
		t.Fatalf("token falso: %v", err)
	}
	verificada, err := svc.VerificarCorreo(context.Background(), token)
	if err != nil || verificada.EmailVerificadoEn == nil {
		t.Fatalf("VerificarCorreo: %+v %v", verificada, err)
	}
}

func TestService_CrearSinConsentimiento(t *testing.T) {
	_, _, err := servicioCon(&repoFake{}).Crear(context.Background(), plataformadomain.NuevaSolicitud{
		RUC: "20100070970", RazonSocial: "Ecommerce SAC", AdminNombre: "Ana", AdminEmail: "ana@ecommerce.test",
	})
	if !errors.Is(err, plataformadomain.ErrSinConsentimiento) {
		t.Fatalf("err=%v want ErrSinConsentimiento", err)
	}
}

func TestService_CrearVerificaRUCEnPadron(t *testing.T) {
	nueva := plataformadomain.NuevaSolicitud{
		RUC: "20100070970", RazonSocial: "Ecommerce S.A.C.", AdminNombre: "Ana",
		AdminEmail: "ana@ecommerce.test", AceptaPrivacidad: true,
	}
	casos := []struct {
		nombre string
		v      plataformadomain.VerificacionRUC
		ok     bool
	}{
		{"no existe", plataformadomain.VerificacionRUC{Fuente: "padron_sunat"}, false},
		{"baja", plataformadomain.VerificacionRUC{Fuente: "padron_sunat", Encontrado: true, Estado: "BAJA DE OFICIO", Condicion: "HABIDO"}, false},
		{"no habido", plataformadomain.VerificacionRUC{Fuente: "padron_sunat", Encontrado: true, Estado: "ACTIVO", Condicion: "NO HABIDO"}, false},
		{"apto", plataformadomain.VerificacionRUC{Fuente: "padron_sunat", Encontrado: true, Estado: "ACTIVO", Condicion: "HABIDO", RazonSocial: "ECOMMERCE SAC"}, true},
	}
	for _, c := range casos {
		repo := &repoFake{}
		svc := servicioCon(repo)
		svc.RUC = rucFake{v: c.v}
		_, _, err := svc.Crear(context.Background(), nueva)
		if c.ok != (err == nil) {
			t.Fatalf("%s: err=%v", c.nombre, err)
		}
		if c.ok && !repo.creada.RUCVerificacion.Coincide {
			t.Fatalf("%s: la razón social debe coincidir: %+v", c.nombre, repo.creada.RUCVerificacion)
		}
	}
}

func TestService_AprobarExigeCorreoVerificado(t *testing.T) {
	repo := &repoFake{solicitud: plataformadomain.Solicitud{
		ID: "s1", RUC: "20100070970", Estado: plataformadomain.SolicitudPendiente,
	}}
	_, err := servicioCon(repo).Aprobar(context.Background(), "s1", "super-1")
	if !errors.Is(err, plataformadomain.ErrCorreoNoVerificado) {
		t.Fatalf("err=%v want ErrCorreoNoVerificado", err)
	}
	if repo.provisto != nil {
		t.Fatal("no debe provisionar sin correo verificado")
	}
}

func TestService_AprobarGeneraCredencialesYProvisiona(t *testing.T) {
	verificado := time.Unix(2000, 0).UTC()
	repo := &repoFake{solicitud: plataformadomain.Solicitud{
		ID: "s1", RUC: "20100070970", RazonSocial: "Ecommerce SAC",
		AdminEmail: "ana@ecommerce.test", AdminNombre: "Ana",
		Estado: plataformadomain.SolicitudPendiente, EmailVerificadoEn: &verificado,
	}}
	svc := servicioCon(repo)

	creds, err := svc.Aprobar(context.Background(), "s1", "super-1")
	if err != nil {
		t.Fatalf("Aprobar: %v", err)
	}
	if creds.AdminPassword != "Temporal123!" || creds.AdminEmail != "ana@ecommerce.test" {
		t.Fatalf("credenciales=%+v", creds)
	}
	if !platformauth.CheckPassword(repo.provisto.AdminPasswordHash, "Temporal123!") {
		t.Fatal("el hash del password no corresponde")
	}
	if repo.provisto.RUC != "20100070970" || repo.provisto.RevisadoPor != "super-1" {
		t.Fatalf("params=%+v", repo.provisto)
	}
}

func TestService_AprobarSolicitudYaRevisada(t *testing.T) {
	repo := &repoFake{solicitud: plataformadomain.Solicitud{
		ID: "s1", Estado: plataformadomain.SolicitudAprobada,
	}}
	svc := servicioCon(repo)
	_, err := svc.Aprobar(context.Background(), "s1", "super-1")
	if !errors.Is(err, plataformadomain.ErrYaRevisada) {
		t.Fatalf("error=%v want ErrYaRevisada", err)
	}
}

func TestService_RechazarConMotivoPorDefecto(t *testing.T) {
	repo := &repoFake{solicitud: plataformadomain.Solicitud{ID: "s1", Estado: plataformadomain.SolicitudPendiente}}
	svc := servicioCon(repo)

	got, err := svc.Rechazar(context.Background(), "s1", "super-1", "   ")
	if err != nil {
		t.Fatalf("Rechazar: %v", err)
	}
	if got.Estado != plataformadomain.SolicitudRechazada {
		t.Fatalf("estado=%s", got.Estado)
	}
	if repo.rechazo == nil || !strings.Contains(*repo.rechazo, "operador") {
		t.Fatalf("motivo=%v", repo.rechazo)
	}
}
