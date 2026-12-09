package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/redis"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
)

type invitacionRepoTest struct {
	inv  *notificaciones.Invitacion
	err  error
	hash string
}

func (f *invitacionRepoTest) Crear(context.Context, notificaciones.Invitacion) error { return nil }
func (f *invitacionRepoTest) ObtenerPorHash(context.Context, string) (*notificaciones.Invitacion, error) {
	return f.inv, f.err
}
func (f *invitacionRepoTest) Aceptar(_ context.Context, hash, _ string, _ time.Time) (*notificaciones.Invitacion, error) {
	f.hash = hash
	return f.inv, f.err
}

type outboxTest struct{}

func (outboxTest) Enqueue(context.Context, notificaciones.Mensaje) error        { return nil }
func (outboxTest) Claim(context.Context, int) ([]notificaciones.Mensaje, error) { return nil, nil }
func (outboxTest) MarkDone(context.Context, string) error                       { return nil }
func (outboxTest) MarkRetry(context.Context, string, string, time.Time) error   { return nil }
func (outboxTest) MarkFailed(context.Context, string, string) error             { return nil }

type sessionStoreTest struct{}

func (sessionStoreTest) Create(context.Context, string, redis.SessionData) error { return nil }
func (sessionStoreTest) Get(context.Context, string) (*redis.SessionData, error) { return nil, nil }
func (sessionStoreTest) Delete(context.Context, string) error                    { return nil }
func (sessionStoreTest) DeleteForUser(context.Context, string, string) (int, error) {
	return 1, nil
}

func apiInvitacion(repo *invitacionRepoTest) *API {
	return &API{
		sessions: sessionStoreTest{},
		notificaciones: notificaciones.NewService(
			outboxTest{}, repo, "http://localhost:3000",
		),
	}
}

func TestConsultarInvitacion(t *testing.T) {
	repo := &invitacionRepoTest{inv: &notificaciones.Invitacion{
		ID: "i1", Email: "ana@test.local", Nombre: "Ana", EmpresaNombre: "Empresa SAC",
		Rol: "cajero", ExpiraEn: time.Now().Add(time.Hour),
	}}
	api := apiInvitacion(repo)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/invitaciones/tok", nil)
	req.SetPathValue("token", "tok")
	rec := httptest.NewRecorder()
	api.consultarInvitacion(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "ana@test.local") {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestConsultarInvitacion_Vencida(t *testing.T) {
	repo := &invitacionRepoTest{inv: &notificaciones.Invitacion{ExpiraEn: time.Now().Add(-time.Hour)}}
	api := apiInvitacion(repo)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/invitaciones/tok", nil)
	req.SetPathValue("token", "tok")
	rec := httptest.NewRecorder()
	api.consultarInvitacion(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want 400", rec.Code)
	}
}

func TestAceptarInvitacion(t *testing.T) {
	repo := &invitacionRepoTest{inv: &notificaciones.Invitacion{
		ID: "i1", UsuarioID: "u1", Email: "ana@test.local", Rol: "cajero",
		ExpiraEn: time.Now().Add(time.Hour),
	}}
	api := apiInvitacion(repo)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/invitaciones/tok",
		strings.NewReader(`{"password":"Nueva123!"}`))
	req.SetPathValue("token", "tok")
	rec := httptest.NewRecorder()
	api.aceptarInvitacion(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if repo.hash == "" {
		t.Fatal("no se hasheó el password")
	}
}

func TestAceptarInvitacion_PasswordCorta(t *testing.T) {
	repo := &invitacionRepoTest{inv: &notificaciones.Invitacion{
		ID: "i1", UsuarioID: "u1", ExpiraEn: time.Now().Add(time.Hour),
	}}
	api := apiInvitacion(repo)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/invitaciones/tok",
		strings.NewReader(`{"password":"corta"}`))
	req.SetPathValue("token", "tok")
	rec := httptest.NewRecorder()
	api.aceptarInvitacion(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want 400", rec.Code)
	}
}
