package notificaciones_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

type outboxFake struct {
	enviados []notificaciones.Mensaje
	done     []string
	retry    []string
	failed   []string
}

func (f *outboxFake) Enqueue(_ context.Context, msg notificaciones.Mensaje) error {
	f.enviados = append(f.enviados, msg)
	return nil
}
func (f *outboxFake) Claim(context.Context, int) ([]notificaciones.Mensaje, error) {
	return nil, nil
}
func (f *outboxFake) MarkDone(_ context.Context, id string) error {
	f.done = append(f.done, id)
	return nil
}
func (f *outboxFake) MarkRetry(_ context.Context, id, _ string, _ time.Time) error {
	f.retry = append(f.retry, id)
	return nil
}
func (f *outboxFake) MarkFailed(_ context.Context, id, _ string) error {
	f.failed = append(f.failed, id)
	return nil
}

type invitacionRepoFake struct {
	creada       *notificaciones.Invitacion
	inv          *notificaciones.Invitacion
	passwordHash string
	err          error
}

func (f *invitacionRepoFake) Crear(_ context.Context, inv notificaciones.Invitacion) error {
	f.creada = &inv
	return nil
}
func (f *invitacionRepoFake) ObtenerPorHash(context.Context, string) (*notificaciones.Invitacion, error) {
	return f.inv, f.err
}
func (f *invitacionRepoFake) Aceptar(_ context.Context, _, passwordHash string, _ time.Time) (*notificaciones.Invitacion, error) {
	f.passwordHash = passwordHash
	return f.inv, f.err
}

func TestService_Invitar(t *testing.T) {
	repo := &invitacionRepoFake{}
	out := &outboxFake{}
	svc := notificaciones.NewService(out, repo, "http://localhost:3000")
	svc.NewID = func() string { return "id-1" }

	err := svc.Invitar(context.Background(), notificaciones.InvitarParams{
		EmpresaID: "e1", EmpresaNombre: "Empresa SAC", UsuarioID: "u1",
		Nombre: "Ana", Email: "ana@test.local", Rol: "cajero", ActorID: "admin-1",
	})
	if err != nil {
		t.Fatalf("Invitar: %v", err)
	}
	if repo.creada == nil || repo.creada.TokenHash == "" || repo.creada.Email != "ana@test.local" {
		t.Fatalf("invitacion=%+v", repo.creada)
	}
	if len(out.enviados) != 1 || !strings.Contains(out.enviados[0].HTML, "/invitacion/") {
		t.Fatalf("mensajes=%+v", out.enviados)
	}
	if out.enviados[0].IdempotencyKey != "invitacion/id-1" {
		t.Fatalf("idempotency=%q", out.enviados[0].IdempotencyKey)
	}
}

func TestService_Aceptar(t *testing.T) {
	repo := &invitacionRepoFake{inv: &notificaciones.Invitacion{ID: "i1", Email: "ana@test.local"}}
	svc := notificaciones.NewService(&outboxFake{}, repo, "")

	if _, err := svc.Aceptar(context.Background(), "token", "corta"); !errors.Is(err, notificaciones.ErrPasswordCorta) {
		t.Fatalf("password corta: %v", err)
	}
	if _, err := svc.Aceptar(context.Background(), "token", "Nueva123!"); err != nil {
		t.Fatalf("Aceptar: %v", err)
	}
	if !platformauth.CheckPassword(repo.passwordHash, "Nueva123!") {
		t.Fatal("hash de password incorrecto")
	}
}

func TestService_NotificarSolicitud(t *testing.T) {
	out := &outboxFake{}
	svc := notificaciones.NewService(out, &invitacionRepoFake{}, "")
	err := svc.NotificarSolicitud(context.Background(), notificaciones.SolicitudNotificacion{
		ID: "s1", RazonSocial: "Empresa SAC", RUC: "20100070970",
		AdminNombre: "Ana", AdminEmail: "ana@test.local",
	}, []string{"super1@test.local", "super2@test.local"})
	if err != nil {
		t.Fatalf("NotificarSolicitud: %v", err)
	}
	if len(out.enviados) != 2 {
		t.Fatalf("mensajes=%d", len(out.enviados))
	}
}

type senderFake struct {
	err error
}

func (s senderFake) Enviar(context.Context, notificaciones.Mensaje) error { return s.err }

type claimFake struct {
	msgs []notificaciones.Mensaje
	out  *outboxFake
}

func (c *claimFake) Enqueue(context.Context, notificaciones.Mensaje) error { return nil }
func (c *claimFake) Claim(context.Context, int) ([]notificaciones.Mensaje, error) {
	return c.msgs, nil
}
func (c *claimFake) MarkDone(_ context.Context, id string) error {
	c.out.done = append(c.out.done, id)
	return nil
}
func (c *claimFake) MarkRetry(_ context.Context, id, _ string, _ time.Time) error {
	c.out.retry = append(c.out.retry, id)
	return nil
}
func (c *claimFake) MarkFailed(_ context.Context, id, _ string) error {
	c.out.failed = append(c.out.failed, id)
	return nil
}

func TestProcessor_ExitoRetryYFallo(t *testing.T) {
	out := &outboxFake{}
	box := &claimFake{out: out, msgs: []notificaciones.Mensaje{
		{ID: "ok", Intentos: 1},
		{ID: "retry", Intentos: 1},
		{ID: "fail", Intentos: 5},
	}}
	p := &notificaciones.Processor{Outbox: box, Sender: senderFake{err: errors.New("boom")}, MaxIntentos: 5}
	if err := p.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if len(out.retry) != 2 || len(out.failed) != 1 {
		t.Fatalf("retry=%v failed=%v", out.retry, out.failed)
	}
}
