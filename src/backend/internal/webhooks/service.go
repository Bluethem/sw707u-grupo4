package webhooks

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/google/uuid"
)

type Service struct {
	Repo         Repository
	Comprobantes ports.ComprobanteQuery
	NewID        func() string
	Now          func() time.Time
}

func NewService(repo Repository, comprobantes ports.ComprobanteQuery) *Service {
	return &Service{
		Repo: repo, Comprobantes: comprobantes,
		NewID: uuid.NewString, Now: time.Now,
	}
}

// EncolarEstadoComprobante implementa ports.WebhookPublisher. Solo encola si
// hay keys activas con webhook para el evento.
func (s *Service) EncolarEstadoComprobante(ctx context.Context, empresaID, comprobanteID, evento string) error {
	if !EventoValido(evento) || s.Repo == nil || s.Comprobantes == nil {
		return nil
	}
	destinos, err := s.Repo.Destinos(ctx, empresaID, evento)
	if err != nil {
		return err
	}
	if len(destinos) == 0 {
		return nil
	}
	comprobante, err := s.Comprobantes.GetByID(ctx, empresaID, comprobanteID)
	if err != nil {
		return err
	}
	if comprobante == nil {
		return nil
	}
	payload, err := json.Marshal(map[string]any{
		"evento":     evento,
		"empresa_id": empresaID,
		"comprobante": map[string]any{
			"id": comprobante.ID, "tipo": comprobante.Tipo, "serie": comprobante.Serie,
			"numero": comprobante.Numero, "estado": comprobante.Estado,
			"total": comprobante.Total, "cliente": comprobante.Cliente,
		},
		"ocurrido_en": s.now(),
	})
	if err != nil {
		return fmt.Errorf("serializar webhook: %w", err)
	}
	for _, destino := range destinos {
		if err := s.Repo.Enqueue(ctx, Entrega{
			ID: s.newID(), APIKeyID: destino.APIKeyID, EmpresaID: empresaID,
			Evento: evento, ComprobanteID: comprobanteID,
			URL: destino.URL, Secret: destino.Secret, Payload: payload,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Probar(ctx context.Context, empresaID, apiKeyID string) (string, error) {
	cfg, err := s.Repo.ObtenerConfig(ctx, empresaID, apiKeyID)
	if err != nil {
		return "", err
	}
	if cfg == nil || cfg.URL == "" {
		return "", ErrNoConfigurado
	}
	secret, err := s.Repo.ObtenerSecreto(ctx, empresaID, apiKeyID)
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(map[string]any{
		"evento": EventoTest, "empresa_id": empresaID, "ocurrido_en": s.now(),
	})
	if err != nil {
		return "", err
	}
	id := s.newID()
	if err := s.Repo.Enqueue(ctx, Entrega{
		ID: id, APIKeyID: apiKeyID, EmpresaID: empresaID,
		Evento: EventoTest, URL: cfg.URL, Secret: secret, Payload: payload,
	}); err != nil {
		return "", err
	}
	return id, nil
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

// GenerarSecreto crea el secreto compartido de firma.
func GenerarSecreto() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return "whsec_" + hex.EncodeToString(raw), nil
}

// ValidarURL limita los webhooks a HTTP(S) públicos y evita SSRF básico hacia
// direcciones privadas o loopback literales.
func ValidarURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("webhook_url requerida")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("webhook_url invalida")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("webhook_url debe usar http o https")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return fmt.Errorf("webhook_url no puede apuntar a localhost")
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified()) {
		return fmt.Errorf("webhook_url no puede apuntar a una IP privada")
	}
	return nil
}
