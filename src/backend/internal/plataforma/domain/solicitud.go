package domain

import (
	"fmt"
	"strings"
	"time"

	facturaciondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
)

type EstadoSolicitud string

const (
	SolicitudPendiente EstadoSolicitud = "pendiente"
	SolicitudAprobada  EstadoSolicitud = "aprobada"
	SolicitudRechazada EstadoSolicitud = "rechazada"
)

var (
	ErrNoEncontrada = fmt.Errorf("%w: solicitud no encontrada", gestiondomain.ErrNoEncontrado)
	ErrYaRevisada   = fmt.Errorf("%w: la solicitud ya fue revisada", gestiondomain.ErrConflicto)
)

type Solicitud struct {
	ID            string          `json:"id"`
	RUC           string          `json:"ruc"`
	RazonSocial   string          `json:"razon_social"`
	AdminNombre   string          `json:"admin_nombre"`
	AdminEmail    string          `json:"admin_email"`
	Estado        EstadoSolicitud `json:"estado"`
	MotivoRechazo string          `json:"motivo_rechazo,omitempty"`
	RevisadoPor   *string         `json:"revisado_por,omitempty"`
	RevisadoEn    *time.Time      `json:"revisado_en,omitempty"`
	CreadoEn      time.Time       `json:"creado_en"`
}

type NuevaSolicitud struct {
	RUC         string
	RazonSocial string
	AdminNombre string
	AdminEmail  string
}

func (n NuevaSolicitud) Normalizar() NuevaSolicitud {
	return NuevaSolicitud{
		RUC:         strings.TrimSpace(n.RUC),
		RazonSocial: strings.TrimSpace(n.RazonSocial),
		AdminNombre: strings.TrimSpace(n.AdminNombre),
		AdminEmail:  gestiondomain.NormalizarEmail(n.AdminEmail),
	}
}

func (n NuevaSolicitud) Validar() error {
	if n.RUC == "" || n.RazonSocial == "" || n.AdminNombre == "" || n.AdminEmail == "" {
		return fmt.Errorf("%w: ruc, razon social, responsable y correo son requeridos", gestiondomain.ErrInvalido)
	}
	if err := facturaciondomain.ValidarRUC(n.RUC); err != nil {
		return fmt.Errorf("%w: %v", gestiondomain.ErrInvalido, err)
	}
	if err := gestiondomain.ValidarEmail(n.AdminEmail); err != nil {
		return err
	}
	if len(n.RazonSocial) > 200 || len(n.AdminNombre) > 120 {
		return fmt.Errorf("%w: nombre demasiado largo", gestiondomain.ErrInvalido)
	}
	return nil
}

// ProvisionarParams lleva todo lo generado fuera de la transacción (hashes,
// IDs) para que el adaptador solo inserte y confirme.
type ProvisionarParams struct {
	SolicitudID       string
	EmpresaID         string
	RUC               string
	RazonSocial       string
	DomicilioFiscal   string
	Regimen           string
	AdminID           string
	AdminEmail        string
	AdminNombre       string
	AdminPasswordHash string
	APIKeyID          string
	APIKeyHash        string
	APIKeyPrefix      string
	Scopes            []string
	RateLimitPerMin   int
	DailyRequestLimit int
	RevisadoPor       string
	Ahora             time.Time
}

type Credenciales struct {
	EmpresaID     string `json:"empresa_id"`
	RUC           string `json:"ruc"`
	RazonSocial   string `json:"razon_social"`
	AdminEmail    string `json:"admin_email"`
	AdminPassword string `json:"admin_password"`
	APIKey        string `json:"api_key"`
	APIKeyID      string `json:"api_key_id"`
}
