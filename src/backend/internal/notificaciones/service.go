package notificaciones

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/google/uuid"
)

var (
	ErrInvitacionInvalida = errors.New("invitacion invalida o vencida")
	ErrPasswordCorta      = errors.New("la contraseña debe tener al menos 8 caracteres")
)

type Service struct {
	Outbox       Outbox
	Invitaciones InvitacionRepo
	FrontendURL  string
	Expira       time.Duration
	NewID        func() string
	Now          func() time.Time
}

func NewService(outbox Outbox, invitaciones InvitacionRepo, frontendURL string) *Service {
	return &Service{
		Outbox: outbox, Invitaciones: invitaciones, FrontendURL: frontendURL,
		Expira: 72 * time.Hour, NewID: uuid.NewString, Now: time.Now,
	}
}

type InvitarParams struct {
	EmpresaID     string
	EmpresaNombre string
	UsuarioID     string
	Nombre        string
	Email         string
	Rol           string
	ActorID       string
}

// Invitar crea la invitación y encola el correo. No lanza el error del envío:
// el worker reintenta; el usuario conserva además su contraseña temporal.
func (s *Service) Invitar(ctx context.Context, p InvitarParams) error {
	token, err := generarToken()
	if err != nil {
		return fmt.Errorf("generar token invitacion: %w", err)
	}
	ahora := s.now()
	id := s.newID()
	inv := Invitacion{
		ID: id, EmpresaID: p.EmpresaID, EmpresaNombre: p.EmpresaNombre,
		UsuarioID: p.UsuarioID, Nombre: p.Nombre, Email: p.Email, Rol: p.Rol,
		TokenHash: platformauth.HashAPIKey(token),
		ExpiraEn:  ahora.Add(s.expira()),
		CreadoPor: p.ActorID, CreadoEn: ahora,
	}
	if err := s.Invitaciones.Crear(ctx, inv); err != nil {
		return fmt.Errorf("crear invitacion: %w", err)
	}

	url := strings.TrimRight(s.FrontendURL, "/") + "/invitacion/" + token
	htmlBody, text := InvitacionEmail(p.Nombre, p.EmpresaNombre, p.Rol, url, int(s.expira().Hours()))
	return s.Outbox.Enqueue(ctx, Mensaje{
		ID: s.newID(), To: p.Email, Subject: AsuntoInvitacion,
		HTML: htmlBody, Text: text, IdempotencyKey: "invitacion/" + id,
	})
}

func (s *Service) Aceptar(ctx context.Context, token, password string) (*Invitacion, error) {
	if len(strings.TrimSpace(password)) < 8 {
		return nil, ErrPasswordCorta
	}
	hash, err := platformauth.HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("hashear password: %w", err)
	}
	return s.Invitaciones.Aceptar(ctx, platformauth.HashAPIKey(strings.TrimSpace(token)), hash, s.now())
}

func (s *Service) ConsultarInvitacion(ctx context.Context, token string) (*Invitacion, error) {
	inv, err := s.Invitaciones.ObtenerPorHash(ctx, platformauth.HashAPIKey(strings.TrimSpace(token)))
	if err != nil {
		return nil, err
	}
	if inv == nil || inv.UsadoEn != nil || !inv.ExpiraEn.After(s.now()) {
		return nil, ErrInvitacionInvalida
	}
	return inv, nil
}

type SolicitudNotificacion struct {
	ID          string
	RazonSocial string
	RUC         string
	AdminNombre string
	AdminEmail  string
}

func (s *Service) NotificarSolicitud(ctx context.Context, solicitud SolicitudNotificacion, destinatarios []string) error {
	htmlBody, text := SolicitudEmail(solicitud.RazonSocial, solicitud.RUC, solicitud.AdminNombre, solicitud.AdminEmail)
	for _, destino := range destinatarios {
		destino = strings.TrimSpace(destino)
		if destino == "" {
			continue
		}
		if err := s.Outbox.Enqueue(ctx, Mensaje{
			ID: s.newID(), To: destino, Subject: AsuntoSolicitud,
			HTML: htmlBody, Text: text,
			IdempotencyKey: "solicitud-empresa/" + solicitud.ID + "/" + destino,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) NotificarRechazo(ctx context.Context, solicitud SolicitudNotificacion, motivo string) error {
	htmlBody, text := RechazoEmail(solicitud.RazonSocial, motivo)
	return s.Outbox.Enqueue(ctx, Mensaje{
		ID: s.newID(), To: solicitud.AdminEmail, Subject: AsuntoRechazo,
		HTML: htmlBody, Text: text,
		IdempotencyKey: "solicitud-rechazo/" + solicitud.ID,
	})
}

// EnviarVerificacionSolicitud manda al solicitante el enlace para confirmar
// su correo. La solicitud no llega a los superadmins hasta que lo confirme.
func (s *Service) EnviarVerificacionSolicitud(ctx context.Context, solicitud SolicitudNotificacion, token string, vigencia time.Duration) error {
	htmlBody, text := VerificacionCorreoEmail(solicitud.AdminNombre, solicitud.RazonSocial,
		URLVerificacion(s.FrontendURL, token), int(vigencia.Hours()))
	return s.Outbox.Enqueue(ctx, Mensaje{
		ID: s.newID(), To: solicitud.AdminEmail, Subject: AsuntoVerificacionCorreo,
		HTML: htmlBody, Text: text,
		IdempotencyKey: "solicitud-verificacion/" + solicitud.ID,
	})
}

// URLVerificacion es la página del frontend que confirma el correo.
func URLVerificacion(frontendURL, token string) string {
	return strings.TrimRight(frontendURL, "/") + "/verificar-correo/" + token
}

type SolicitudDesarrolladorNotificacion struct {
	ID            string
	EmpresaNombre string
	Nombre        string
	Email         string
}

func (s *Service) NotificarSolicitudDesarrollador(
	ctx context.Context, solicitud SolicitudDesarrolladorNotificacion, destinatarios []string,
) error {
	htmlBody, text := SolicitudDesarrolladorEmail(solicitud.EmpresaNombre, solicitud.Nombre, solicitud.Email)
	for _, destino := range destinatarios {
		destino = strings.TrimSpace(destino)
		if destino == "" {
			continue
		}
		if err := s.Outbox.Enqueue(ctx, Mensaje{
			ID: s.newID(), To: destino, Subject: AsuntoSolicitudDesarrollador,
			HTML: htmlBody, Text: text,
			IdempotencyKey: "solicitud-desarrollador/" + solicitud.ID + "/" + destino,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) NotificarRechazoDesarrollador(
	ctx context.Context, solicitud SolicitudDesarrolladorNotificacion, motivo string,
) error {
	htmlBody, text := RechazoDesarrolladorEmail(solicitud.EmpresaNombre, motivo)
	return s.Outbox.Enqueue(ctx, Mensaje{
		ID: s.newID(), To: solicitud.Email, Subject: AsuntoRechazoDesarrollador,
		HTML: htmlBody, Text: text,
		IdempotencyKey: "solicitud-desarrollador-rechazo/" + solicitud.ID,
	})
}

func (s *Service) newID() string {
	if s.NewID != nil {
		return s.NewID()
	}
	return uuid.NewString()
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) expira() time.Duration {
	if s.Expira > 0 {
		return s.Expira
	}
	return 72 * time.Hour
}

func generarToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}
