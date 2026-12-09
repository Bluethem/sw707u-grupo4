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

func servicioCon(repo plataformaapp.Repo) *plataformaapp.Service {
	svc := plataformaapp.NewService(repo)
	svc.NewID = func() string { return "id-fijo" }
	svc.NewPassword = func() (string, error) { return "Temporal123!", nil }
	return svc
}

func TestService_CrearNormalizaYValida(t *testing.T) {
	repo := &repoFake{}
	svc := servicioCon(repo)

	got, err := svc.Crear(context.Background(), plataformadomain.NuevaSolicitud{
		RUC: "20100070970", RazonSocial: "  Ecommerce SAC ",
		AdminNombre: " Ana ", AdminEmail: " ANA@Ecommerce.TEST ",
	})
	if err != nil {
		t.Fatalf("Crear: %v", err)
	}
	if got.ID != "id-fijo" || got.AdminEmail != "ana@ecommerce.test" || got.Estado != plataformadomain.SolicitudPendiente {
		t.Fatalf("solicitud=%+v", got)
	}
	if repo.creada == nil || repo.creada.RazonSocial != "Ecommerce SAC" {
		t.Fatalf("repo.creada=%+v", repo.creada)
	}

	if _, err := svc.Crear(context.Background(), plataformadomain.NuevaSolicitud{}); err == nil {
		t.Fatal("solicitud vacia debe fallar")
	}
}

func TestService_AprobarGeneraCredencialesYProvisiona(t *testing.T) {
	repo := &repoFake{solicitud: plataformadomain.Solicitud{
		ID: "s1", RUC: "20100070970", RazonSocial: "Ecommerce SAC",
		AdminEmail: "ana@ecommerce.test", AdminNombre: "Ana",
		Estado: plataformadomain.SolicitudPendiente,
	}}
	svc := servicioCon(repo)

	creds, err := svc.Aprobar(context.Background(), "s1", "super-1")
	if err != nil {
		t.Fatalf("Aprobar: %v", err)
	}
	if creds.AdminPassword != "Temporal123!" || creds.APIKey == "" || creds.APIKeyID != "id-fijo" {
		t.Fatalf("credenciales=%+v", creds)
	}
	if !platformauth.CheckPassword(repo.provisto.AdminPasswordHash, "Temporal123!") {
		t.Fatal("el hash del password no corresponde")
	}
	if repo.provisto.APIKeyHash != platformauth.HashAPIKey(creds.APIKey) {
		t.Fatal("el hash de la key no corresponde")
	}
	if repo.provisto.RUC != "20100070970" || repo.provisto.RevisadoPor != "super-1" {
		t.Fatalf("params=%+v", repo.provisto)
	}
	if len(repo.provisto.Scopes) == 0 || repo.provisto.RateLimitPerMin <= 0 || repo.provisto.DailyRequestLimit <= 0 {
		t.Fatalf("scopes/limites=%+v", repo.provisto)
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
