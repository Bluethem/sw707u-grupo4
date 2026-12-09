package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/google/uuid"
)

// Repo es la persistencia de solicitudes. Provisionar debe ser atómico:
// empresa + admin + series + API key + cambio de estado.
type Repo interface {
	Crear(ctx context.Context, s plataformadomain.Solicitud) (plataformadomain.Solicitud, error)
	Listar(ctx context.Context, estado plataformadomain.EstadoSolicitud) ([]plataformadomain.Solicitud, error)
	Obtener(ctx context.Context, id string) (plataformadomain.Solicitud, error)
	Provisionar(ctx context.Context, p plataformadomain.ProvisionarParams) error
	Rechazar(ctx context.Context, id, revisadoPor, motivo string, ahora time.Time) (plataformadomain.Solicitud, error)
}

type Service struct {
	Repo              Repo
	Scopes            []string
	RateLimitPerMin   int
	DailyRequestLimit int
	NewID             func() string
	NewPassword       func() (string, error)
}

func NewService(repo Repo) *Service {
	return &Service{
		Repo: repo, Scopes: platformauth.ScopesNegocio(),
		RateLimitPerMin: 60, DailyRequestLimit: 1000,
		NewID:       uuid.NewString,
		NewPassword: func() (string, error) { return platformauth.GenerateTemporaryPassword(12) },
	}
}

func (s *Service) Crear(ctx context.Context, input plataformadomain.NuevaSolicitud) (plataformadomain.Solicitud, error) {
	input = input.Normalizar()
	if err := input.Validar(); err != nil {
		return plataformadomain.Solicitud{}, err
	}
	solicitud := plataformadomain.Solicitud{
		ID:          s.newID(),
		RUC:         input.RUC,
		RazonSocial: input.RazonSocial,
		AdminNombre: input.AdminNombre,
		AdminEmail:  input.AdminEmail,
		Estado:      plataformadomain.SolicitudPendiente,
	}
	return s.Repo.Crear(ctx, solicitud)
}

func (s *Service) Listar(ctx context.Context, estado string) ([]plataformadomain.Solicitud, error) {
	filtro, err := parseEstado(estado)
	if err != nil {
		return nil, err
	}
	return s.Repo.Listar(ctx, filtro)
}

func (s *Service) Rechazar(ctx context.Context, id, actor, motivo string) (plataformadomain.Solicitud, error) {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(actor) == "" {
		return plataformadomain.Solicitud{}, fmt.Errorf("id y revisor son requeridos")
	}
	motivo = strings.TrimSpace(motivo)
	if motivo == "" {
		motivo = "rechazada por el operador"
	}
	return s.Repo.Rechazar(ctx, id, actor, motivo, time.Now().UTC())
}

func (s *Service) Aprobar(ctx context.Context, id, actor string) (plataformadomain.Credenciales, error) {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(actor) == "" {
		return plataformadomain.Credenciales{}, fmt.Errorf("id y revisor son requeridos")
	}
	solicitud, err := s.Repo.Obtener(ctx, id)
	if err != nil {
		return plataformadomain.Credenciales{}, err
	}
	if solicitud.Estado != plataformadomain.SolicitudPendiente {
		return plataformadomain.Credenciales{}, plataformadomain.ErrYaRevisada
	}

	password, err := s.newPassword()
	if err != nil {
		return plataformadomain.Credenciales{}, err
	}
	passwordHash, err := platformauth.HashPassword(password)
	if err != nil {
		return plataformadomain.Credenciales{}, fmt.Errorf("hashear password: %w", err)
	}
	key, keyHash, err := platformauth.GenerateAPIKey()
	if err != nil {
		return plataformadomain.Credenciales{}, err
	}
	empresaID := s.newID()
	adminID := s.newID()
	keyID := s.newID()

	params := plataformadomain.ProvisionarParams{
		SolicitudID:       solicitud.ID,
		EmpresaID:         empresaID,
		RUC:               solicitud.RUC,
		RazonSocial:       solicitud.RazonSocial,
		DomicilioFiscal:   "Perú",
		Regimen:           "general",
		AdminID:           adminID,
		AdminEmail:        solicitud.AdminEmail,
		AdminNombre:       solicitud.AdminNombre,
		AdminPasswordHash: passwordHash,
		APIKeyID:          keyID,
		APIKeyHash:        keyHash,
		APIKeyPrefix:      key[:8],
		Scopes:            s.Scopes,
		RateLimitPerMin:   valueOr(s.RateLimitPerMin, 60),
		DailyRequestLimit: valueOr(s.DailyRequestLimit, 1000),
		RevisadoPor:       actor,
		Ahora:             time.Now().UTC(),
	}
	if err := s.Repo.Provisionar(ctx, params); err != nil {
		return plataformadomain.Credenciales{}, err
	}
	return plataformadomain.Credenciales{
		EmpresaID:     empresaID,
		RUC:           solicitud.RUC,
		RazonSocial:   solicitud.RazonSocial,
		AdminEmail:    solicitud.AdminEmail,
		AdminPassword: password,
		APIKey:        key,
		APIKeyID:      keyID,
	}, nil
}

func (s *Service) newID() string {
	if s.NewID != nil {
		return s.NewID()
	}
	return uuid.NewString()
}

func (s *Service) newPassword() (string, error) {
	if s.NewPassword != nil {
		return s.NewPassword()
	}
	return platformauth.GenerateTemporaryPassword(12)
}

func parseEstado(estado string) (plataformadomain.EstadoSolicitud, error) {
	switch plataformadomain.EstadoSolicitud(strings.TrimSpace(estado)) {
	case "":
		return "", nil
	case plataformadomain.SolicitudPendiente:
		return plataformadomain.SolicitudPendiente, nil
	case plataformadomain.SolicitudAprobada:
		return plataformadomain.SolicitudAprobada, nil
	case plataformadomain.SolicitudRechazada:
		return plataformadomain.SolicitudRechazada, nil
	default:
		return "", fmt.Errorf("%w: estado de solicitud invalido: %s", gestiondomain.ErrInvalido, estado)
	}
}

func valueOr(valor, fallback int) int {
	if valor > 0 {
		return valor
	}
	return fallback
}
