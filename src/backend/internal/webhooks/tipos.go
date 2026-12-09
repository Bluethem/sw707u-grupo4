package webhooks

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNoConfigurado  = errors.New("webhook no configurado")
	ErrAPIKeyInactiva = errors.New("api key revocada")
)

const (
	EventoAceptado  = "comprobante.aceptado"
	EventoRechazado = "comprobante.rechazado"
	EventoObservado = "comprobante.observado"
	EventoAnulado   = "comprobante.anulado"
	EventoTest      = "webhook.test"
)

func EventosValidos() []string {
	return []string{EventoAceptado, EventoRechazado, EventoObservado, EventoAnulado}
}

func EventoValido(evento string) bool {
	for _, valido := range EventosValidos() {
		if valido == evento {
			return true
		}
	}
	return false
}

type Destino struct {
	APIKeyID  string
	EmpresaID string
	URL       string
	Secret    string
}

type Entrega struct {
	ID            string
	APIKeyID      string
	EmpresaID     string
	Evento        string
	ComprobanteID string
	URL           string
	Secret        string
	Payload       []byte
	Intentos      int
}

type EntregaResumen struct {
	ID              string    `json:"id"`
	APIKeyID        string    `json:"api_key_id"`
	Evento          string    `json:"evento"`
	ComprobanteID   string    `json:"comprobante_id,omitempty"`
	Estado          string    `json:"estado"`
	Intentos        int       `json:"intentos"`
	RespuestaStatus int       `json:"respuesta_status"`
	UltimoError     string    `json:"ultimo_error,omitempty"`
	CreadoEn        time.Time `json:"creado_en"`
	ActualizadoEn   time.Time `json:"actualizado_en"`
}

type Config struct {
	URL    string   `json:"url"`
	Events []string `json:"events"`
	Activo bool     `json:"activo"`
}

type Repository interface {
	Destinos(ctx context.Context, empresaID, evento string) ([]Destino, error)
	Enqueue(ctx context.Context, entrega Entrega) error
	Claim(ctx context.Context, limit int) ([]Entrega, error)
	MarkDone(ctx context.Context, id string, status int) error
	MarkRetry(ctx context.Context, id string, status int, errMsg string, next time.Time) error
	MarkFailed(ctx context.Context, id string, status int, errMsg string) error
	ListarEntregas(ctx context.Context, empresaID, apiKeyID string, limit int) ([]EntregaResumen, error)
	Configurar(ctx context.Context, empresaID, apiKeyID, url string, events []string, activo bool, secret string) (string, error)
	ObtenerConfig(ctx context.Context, empresaID, apiKeyID string) (*Config, error)
	ObtenerSecreto(ctx context.Context, empresaID, apiKeyID string) (string, error)
	EliminarConfig(ctx context.Context, empresaID, apiKeyID string) error
}
