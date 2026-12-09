package notificaciones

import (
	"context"
	"time"
)

// Mensaje es una fila de email_outbox ya renderizada.
type Mensaje struct {
	ID             string
	To             string
	Subject        string
	HTML           string
	Text           string
	IdempotencyKey string
	Intentos       int
}

type Outbox interface {
	Enqueue(ctx context.Context, msg Mensaje) error
	Claim(ctx context.Context, limit int) ([]Mensaje, error)
	MarkDone(ctx context.Context, id string) error
	MarkRetry(ctx context.Context, id, errMsg string, next time.Time) error
	MarkFailed(ctx context.Context, id, errMsg string) error
}

type Sender interface {
	Enviar(ctx context.Context, msg Mensaje) error
}

type Invitacion struct {
	ID            string
	EmpresaID     string
	EmpresaNombre string
	UsuarioID     string
	Nombre        string
	Email         string
	Rol           string
	TokenHash     string
	ExpiraEn      time.Time
	UsadoEn       *time.Time
	CreadoPor     string
	CreadoEn      time.Time
}

type InvitacionRepo interface {
	Crear(ctx context.Context, inv Invitacion) error
	ObtenerPorHash(ctx context.Context, hash string) (*Invitacion, error)
	Aceptar(ctx context.Context, hash, passwordHash string, ahora time.Time) (*Invitacion, error)
}
