package domain

import (
	"fmt"
	"strings"
	"time"

	facturaciondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
)

type EstadoSolicitudUsuario string

const (
	SolicitudUsuarioPendiente EstadoSolicitudUsuario = "pendiente"
	SolicitudUsuarioAprobada  EstadoSolicitudUsuario = "aprobada"
	SolicitudUsuarioRechazada EstadoSolicitudUsuario = "rechazada"
)

var (
	ErrSolicitudUsuarioNoEncontrada = fmt.Errorf("%w: solicitud de desarrollador no encontrada", gestiondomain.ErrNoEncontrado)
	ErrSolicitudUsuarioRevisada     = fmt.Errorf("%w: la solicitud ya fue revisada", gestiondomain.ErrConflicto)
)

type SolicitudUsuario struct {
	ID            string                 `json:"id"`
	EmpresaID     string                 `json:"empresa_id"`
	EmpresaNombre string                 `json:"empresa_nombre"`
	EmpresaRUC    string                 `json:"empresa_ruc"`
	Nombre        string                 `json:"nombre"`
	Email         string                 `json:"email"`
	Estado        EstadoSolicitudUsuario `json:"estado"`
	MotivoRechazo string                 `json:"motivo_rechazo,omitempty"`
	RevisadoPor   *string                `json:"revisado_por,omitempty"`
	RevisadoEn    *time.Time             `json:"revisado_en,omitempty"`
	CreadoEn      time.Time              `json:"creado_en"`
}

type NuevaSolicitudUsuario struct {
	RUC    string
	Nombre string
	Email  string
}

func (n NuevaSolicitudUsuario) Normalizar() NuevaSolicitudUsuario {
	return NuevaSolicitudUsuario{
		RUC: strings.TrimSpace(n.RUC), Nombre: strings.TrimSpace(n.Nombre),
		Email: gestiondomain.NormalizarEmail(n.Email),
	}
}

func (n NuevaSolicitudUsuario) Validar() error {
	if n.RUC == "" || n.Nombre == "" || n.Email == "" {
		return fmt.Errorf("%w: ruc, nombre y correo son requeridos", gestiondomain.ErrInvalido)
	}
	if err := facturaciondomain.ValidarRUC(n.RUC); err != nil {
		return fmt.Errorf("%w: %v", gestiondomain.ErrInvalido, err)
	}
	if err := gestiondomain.ValidarEmail(n.Email); err != nil {
		return err
	}
	if len(n.Nombre) > 120 {
		return fmt.Errorf("%w: nombre demasiado largo", gestiondomain.ErrInvalido)
	}
	return nil
}

type AprobarSolicitudUsuarioParams struct {
	SolicitudID  string
	EmpresaID    string
	UsuarioID    string
	Nombre       string
	Email        string
	PasswordHash string
	RevisadoPor  string
	Ahora        time.Time
}
