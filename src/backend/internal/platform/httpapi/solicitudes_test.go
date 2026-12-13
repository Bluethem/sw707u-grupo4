package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	plataformaapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/app"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

type solicitudRepoFake struct {
	solicitud plataformadomain.Solicitud
	creada    *plataformadomain.Solicitud
	provisto  *plataformadomain.ProvisionarParams
}

func (f *solicitudRepoFake) Crear(_ context.Context, s plataformadomain.Solicitud) (plataformadomain.Solicitud, error) {
	s.CreadoEn = time.Unix(1000, 0).UTC()
	f.creada = &s
	return s, nil
}

func (f *solicitudRepoFake) Listar(context.Context, plataformadomain.EstadoSolicitud) ([]plataformadomain.Solicitud, error) {
	return []plataformadomain.Solicitud{f.solicitud}, nil
}

func (f *solicitudRepoFake) Obtener(context.Context, string) (plataformadomain.Solicitud, error) {
	return f.solicitud, nil
}

func (f *solicitudRepoFake) Provisionar(_ context.Context, p plataformadomain.ProvisionarParams) error {
	f.provisto = &p
	return nil
}

func (f *solicitudRepoFake) Rechazar(
	_ context.Context, _ string, revisadoPor, motivo string, ahora time.Time,
) (plataformadomain.Solicitud, error) {
	s := f.solicitud
	s.Estado = plataformadomain.SolicitudRechazada
	s.MotivoRechazo = motivo
	s.RevisadoPor = &revisadoPor
	s.RevisadoEn = &ahora
	return s, nil
}

func (f *solicitudRepoFake) GuardarVerificacionRUC(_ context.Context, _ string, v plataformadomain.VerificacionRUC) (plataformadomain.Solicitud, error) {
	s := f.solicitud
	s.RUCVerificacion = &v
	return s, nil
}

func (f *solicitudRepoFake) VerificarCorreo(context.Context, string, time.Time) (plataformadomain.Solicitud, error) {
	return plataformadomain.Solicitud{}, plataformadomain.ErrTokenVerificacion
}

func TestCrearSolicitudAcceso(t *testing.T) {
	repo := &solicitudRepoFake{}
	svc := plataformaapp.NewService(repo)
	api := &API{solicitudes: svc}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/solicitudes-acceso", strings.NewReader(
		`{"ruc":"20100070970","razon_social":"Ecommerce SAC","admin_nombre":"Ana","admin_email":"ana@ecommerce.test","acepta_privacidad":true}`,
	))
	rec := httptest.NewRecorder()
	api.crearSolicitudAcceso(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s want 201", rec.Code, rec.Body.String())
	}
	if repo.creada == nil || repo.creada.AdminEmail != "ana@ecommerce.test" {
		t.Fatalf("creada=%+v", repo.creada)
	}
}

func TestCrearSolicitudAcceso_Invalida(t *testing.T) {
	api := &API{solicitudes: plataformaapp.NewService(&solicitudRepoFake{})}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/solicitudes-acceso", strings.NewReader(
		`{"ruc":"123","razon_social":"X","admin_nombre":"Ana","admin_email":"ana@ecommerce.test"}`,
	))
	rec := httptest.NewRecorder()
	api.crearSolicitudAcceso(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s want 400", rec.Code, rec.Body.String())
	}
}

func TestCrearSolicitudAcceso_NilService(t *testing.T) {
	api := &API{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/solicitudes-acceso", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	api.crearSolicitudAcceso(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d want 500", rec.Code)
	}
}

func TestAprobarSolicitudAcceso(t *testing.T) {
	verificado := time.Unix(2000, 0).UTC()
	repo := &solicitudRepoFake{solicitud: plataformadomain.Solicitud{
		ID: "s1", RUC: "20100070970", RazonSocial: "Ecommerce SAC",
		AdminEmail: "ana@ecommerce.test", AdminNombre: "Ana",
		Estado: plataformadomain.SolicitudPendiente, EmailVerificadoEn: &verificado,
	}}
	api := &API{solicitudes: plataformaapp.NewService(repo)}
	req := reqWithRol(httptest.NewRequest(http.MethodPost, "/api/v1/plataforma/solicitudes/s1/aprobar", nil),
		"emp-1", platformauth.RolSuperadmin)
	req.SetPathValue("id", "s1")
	rec := httptest.NewRecorder()
	api.aprobarSolicitudAcceso(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s want 200", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"admin_password"`) {
		t.Fatalf("body=%s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"api_key"`) {
		t.Fatalf("la aprobación no debe devolver api_key: %s", rec.Body.String())
	}
	if repo.provisto == nil || repo.provisto.RevisadoPor != "u1" {
		t.Fatalf("provisto=%+v", repo.provisto)
	}
}

func TestRechazarSolicitudAcceso(t *testing.T) {
	repo := &solicitudRepoFake{solicitud: plataformadomain.Solicitud{
		ID: "s1", Estado: plataformadomain.SolicitudPendiente,
	}}
	api := &API{solicitudes: plataformaapp.NewService(repo)}
	req := reqWithRol(httptest.NewRequest(http.MethodPost, "/api/v1/plataforma/solicitudes/s1/rechazar",
		strings.NewReader(`{"motivo":"RUC invalido"}`)), "emp-1", platformauth.RolSuperadmin)
	req.SetPathValue("id", "s1")
	rec := httptest.NewRecorder()
	api.rechazarSolicitudAcceso(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s want 200", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "RUC invalido") {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestListarSolicitudesAcceso(t *testing.T) {
	repo := &solicitudRepoFake{solicitud: plataformadomain.Solicitud{ID: "s1"}}
	api := &API{solicitudes: plataformaapp.NewService(repo)}
	req := reqWithRol(httptest.NewRequest(http.MethodGet, "/api/v1/plataforma/solicitudes", nil),
		"emp-1", platformauth.RolSuperadmin)
	rec := httptest.NewRecorder()
	api.listarSolicitudesAcceso(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"s1"`) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}
