package domain

import (
	"errors"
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
	ErrNoEncontrada       = fmt.Errorf("%w: solicitud no encontrada", gestiondomain.ErrNoEncontrado)
	ErrYaRevisada         = fmt.Errorf("%w: la solicitud ya fue revisada", gestiondomain.ErrConflicto)
	ErrCorreoNoVerificado = fmt.Errorf("%w: el solicitante aún no confirmó su correo", gestiondomain.ErrConflicto)
	ErrTokenVerificacion  = fmt.Errorf("%w: el enlace de verificación no es válido o venció", gestiondomain.ErrInvalido)
	ErrSinConsentimiento  = fmt.Errorf("%w: debes aceptar la política de privacidad", gestiondomain.ErrInvalido)
)

// ErrPadronNoDisponible: no hay padrón SUNAT importado; la solicitud se acepta
// y el superadmin ve que el RUC no fue verificado.
var ErrPadronNoDisponible = errors.New("padrón RUC no disponible")

// PoliticaPrivacidadVersion identifica el texto de la política aceptada; si
// cambia, las nuevas solicitudes registran la nueva versión.
const PoliticaPrivacidadVersion = "2026-12-13"

// VerificacionRUC es lo que SUNAT informa del RUC al momento de la solicitud.
type VerificacionRUC struct {
	// Fuente: padron_sunat, factiliza, zodipe, apiperu, demo, manual o no_configurada.
	Fuente            string    `json:"fuente"`
	Encontrado        bool      `json:"encontrado"`
	RazonSocial       string    `json:"razon_social,omitempty"`
	Estado            string    `json:"estado,omitempty"`    // ACTIVO, BAJA DE OFICIO, …
	Condicion         string    `json:"condicion,omitempty"` // HABIDO, NO HABIDO, …
	Direccion         string    `json:"direccion,omitempty"`
	TipoContribuyente string    `json:"tipo_contribuyente,omitempty"`
	Actividades       []string  `json:"actividades,omitempty"`
	Categoria         Categoria `json:"categoria,omitempty"`
	Coincide          bool      `json:"coincide_razon_social"`
	PersonaNat        bool      `json:"persona_natural"`
	ConsultadoEn      time.Time `json:"consultado_en"`
	PadronFecha       time.Time `json:"padron_fecha,omitempty"`
	// Solo en la verificación manual: quién la registró y su nota.
	VerificadoPor string `json:"verificado_por,omitempty"`
	Nota          string `json:"nota,omitempty"`
}

// Categoria resume si el RUC puede emitir facturas como negocio.
type Categoria string

const (
	// Persona jurídica (RUC 20): empresa, sociedad, asociación, institución.
	CategoriaPersonaJuridica Categoria = "persona_juridica"
	// Persona natural con negocio (rentas de 3.ª categoría): puede facturar.
	CategoriaPersonaNaturalConNegocio Categoria = "persona_natural_con_negocio"
	// Persona natural sin negocio: solo rentas de trabajo o de capital. No
	// puede emitir facturas hasta inscribir una actividad empresarial.
	CategoriaPersonaNaturalSinNegocio Categoria = "persona_natural_sin_negocio"
	// RUC 10 sin el tipo de contribuyente (la fuente no lo informa).
	CategoriaPersonaNaturalSinDeterminar Categoria = "persona_natural_sin_determinar"
	// RUC 15 o 17 (sucesiones, no domiciliados, etc.): revisar a mano.
	CategoriaOtro Categoria = "otro"
)

// ClasificarRUC deduce la categoría del prefijo del RUC y del "tipo de
// contribuyente" que publica SUNAT (vacío si la fuente no lo trae).
func ClasificarRUC(ruc, tipoContribuyente string) Categoria {
	tipo := strings.ToUpper(tipoContribuyente)
	switch {
	case strings.HasPrefix(ruc, "20"):
		return CategoriaPersonaJuridica
	case strings.HasPrefix(ruc, "10"):
		switch {
		case strings.Contains(tipo, "SIN NEGOCIO"):
			return CategoriaPersonaNaturalSinNegocio
		case strings.Contains(tipo, "CON NEGOCIO"), strings.Contains(tipo, "EMPRESA INDIVIDUAL"):
			return CategoriaPersonaNaturalConNegocio
		}
		return CategoriaPersonaNaturalSinDeterminar
	}
	return CategoriaOtro
}

// Apta indica si SUNAT reporta el RUC como activo y habido, y no es una
// persona natural sin negocio.
func (v VerificacionRUC) Apta() bool {
	return v.Encontrado && strings.EqualFold(v.Estado, "ACTIVO") && strings.EqualFold(v.Condicion, "HABIDO") &&
		v.Categoria != CategoriaPersonaNaturalSinNegocio
}

// ErrRUCSinNegocio: el RUC es de una persona natural sin negocio. Lleva los
// datos de SUNAT para que la interfaz explique cómo habilitarlo.
type ErrRUCSinNegocio struct {
	Verificacion VerificacionRUC
}

func (e *ErrRUCSinNegocio) Error() string {
	return fmt.Sprintf("%v: SUNAT registra este RUC como %q; para facturar debe tener una actividad empresarial (rentas de 3.ª categoría)",
		gestiondomain.ErrInvalido, e.Verificacion.TipoContribuyente)
}

func (e *ErrRUCSinNegocio) Unwrap() error { return gestiondomain.ErrInvalido }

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

	// Regimen declarado por la empresa (rus, especial, mype, general; vacío
	// si no lo indicó). El superadmin lo confirma con la ficha RUC.
	Regimen           string           `json:"regimen"`
	EmailVerificadoEn *time.Time       `json:"email_verificado_en,omitempty"`
	ConsentimientoEn  *time.Time       `json:"consentimiento_en,omitempty"`
	PoliticaVersion   string           `json:"politica_version,omitempty"`
	RUCVerificacion   *VerificacionRUC `json:"ruc_verificacion,omitempty"`
	// Solo en memoria: hash del token del correo de verificación.
	TokenHash   string    `json:"-"`
	TokenExpira time.Time `json:"-"`
}

type NuevaSolicitud struct {
	RUC         string
	RazonSocial string
	AdminNombre string
	AdminEmail  string
	Regimen     string
	// AceptaPrivacidad: consentimiento expreso para tratar los datos
	// personales del responsable (Ley 29733, art. 13).
	AceptaPrivacidad bool
}

func (n NuevaSolicitud) Normalizar() NuevaSolicitud {
	return NuevaSolicitud{
		RUC:         strings.TrimSpace(n.RUC),
		RazonSocial: strings.TrimSpace(n.RazonSocial),
		AdminNombre: strings.TrimSpace(n.AdminNombre),
		AdminEmail:  gestiondomain.NormalizarEmail(n.AdminEmail),
		Regimen:     strings.ToLower(strings.TrimSpace(n.Regimen)),

		AceptaPrivacidad: n.AceptaPrivacidad,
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
	if n.Regimen != "" {
		if err := gestiondomain.ValidarRegimen(n.Regimen); err != nil {
			return err
		}
	}
	if !n.AceptaPrivacidad {
		return ErrSinConsentimiento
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
	RevisadoPor       string
	Ahora             time.Time
}

type Credenciales struct {
	EmpresaID     string `json:"empresa_id"`
	RUC           string `json:"ruc"`
	RazonSocial   string `json:"razon_social"`
	AdminEmail    string `json:"admin_email"`
	AdminPassword string `json:"admin_password"`
	AdminID       string `json:"-"`
	AdminNombre   string `json:"-"`
}
