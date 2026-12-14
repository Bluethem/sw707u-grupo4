package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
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
	// VerificarCorreo marca verificada la solicitud pendiente con ese hash de
	// token si no venció; si no, devuelve ErrTokenVerificacion.
	VerificarCorreo(ctx context.Context, tokenHash string, ahora time.Time) (plataformadomain.Solicitud, error)
	// GuardarVerificacionRUC reemplaza la verificación del RUC de una solicitud pendiente.
	GuardarVerificacionRUC(ctx context.Context, id string, v plataformadomain.VerificacionRUC) (plataformadomain.Solicitud, error)
}

// ConsultaRUC obtiene de SUNAT (padrón) los datos de un RUC. Devuelve
// ErrPadronNoDisponible si no hay fuente cargada.
type ConsultaRUC interface {
	Consultar(ctx context.Context, ruc string) (plataformadomain.VerificacionRUC, error)
}

// ErrPadronNoDisponible: ver plataformadomain.ErrPadronNoDisponible.
var ErrPadronNoDisponible = plataformadomain.ErrPadronNoDisponible

type Service struct {
	Repo        Repo
	RUC         ConsultaRUC
	NewID       func() string
	NewPassword func() (string, error)
	Now         func() time.Time
	// TokenTTL es la vigencia del enlace de verificación (48 h por defecto).
	TokenTTL time.Duration
}

func NewService(repo Repo) *Service {
	return &Service{
		Repo:        repo,
		NewID:       uuid.NewString,
		NewPassword: func() (string, error) { return platformauth.GenerateTemporaryPassword(12) },
	}
}

// Crear registra la solicitud pendiente de verificar el correo y devuelve el
// token que va en el enlace del correo (solo se guarda su hash).
func (s *Service) Crear(ctx context.Context, input plataformadomain.NuevaSolicitud) (plataformadomain.Solicitud, string, error) {
	input = input.Normalizar()
	if err := input.Validar(); err != nil {
		return plataformadomain.Solicitud{}, "", err
	}
	verificacion, err := s.verificarRUC(ctx, input)
	if err != nil {
		return plataformadomain.Solicitud{}, "", err
	}
	token, err := generarTokenVerificacion()
	if err != nil {
		return plataformadomain.Solicitud{}, "", fmt.Errorf("generar token verificacion: %w", err)
	}
	ahora := s.now()
	solicitud := plataformadomain.Solicitud{
		ID:               s.newID(),
		RUC:              input.RUC,
		RazonSocial:      input.RazonSocial,
		AdminNombre:      input.AdminNombre,
		AdminEmail:       input.AdminEmail,
		Regimen:          input.Regimen,
		Estado:           plataformadomain.SolicitudPendiente,
		ConsentimientoEn: &ahora,
		PoliticaVersion:  plataformadomain.PoliticaPrivacidadVersion,
		RUCVerificacion:  verificacion,
		TokenHash:        platformauth.HashAPIKey(token),
		TokenExpira:      ahora.Add(s.tokenTTL()),
	}
	creada, err := s.Repo.Crear(ctx, solicitud)
	if err != nil {
		return plataformadomain.Solicitud{}, "", err
	}
	return creada, token, nil
}

// VerificarCorreo confirma el correo del solicitante con el token del enlace.
func (s *Service) VerificarCorreo(ctx context.Context, token string) (plataformadomain.Solicitud, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return plataformadomain.Solicitud{}, plataformadomain.ErrTokenVerificacion
	}
	return s.Repo.VerificarCorreo(ctx, platformauth.HashAPIKey(token), s.now())
}

// verificarRUC consulta el padrón SUNAT. Si hay padrón, el RUC debe existir y
// estar ACTIVO y HABIDO; si no hay padrón, se registra que no se verificó.
func (s *Service) verificarRUC(ctx context.Context, input plataformadomain.NuevaSolicitud) (*plataformadomain.VerificacionRUC, error) {
	if s.RUC == nil {
		return &plataformadomain.VerificacionRUC{Fuente: "no_configurada", ConsultadoEn: s.now()}, nil
	}
	v, err := s.RUC.Consultar(ctx, input.RUC)
	if errors.Is(err, ErrPadronNoDisponible) {
		return &plataformadomain.VerificacionRUC{Fuente: "no_configurada", ConsultadoEn: s.now()}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("consultar RUC: %w", err)
	}
	v.ConsultadoEn = s.now()
	v.PersonaNat = !strings.HasPrefix(input.RUC, "20")
	v.Categoria = plataformadomain.ClasificarRUC(input.RUC, v.TipoContribuyente)
	if !v.Encontrado {
		return nil, fmt.Errorf("%w: el RUC %s no figura en SUNAT", gestiondomain.ErrInvalido, input.RUC)
	}
	if v.Categoria == plataformadomain.CategoriaPersonaNaturalSinNegocio {
		return nil, &plataformadomain.ErrRUCSinNegocio{Verificacion: v}
	}
	if !v.Apta() {
		return nil, fmt.Errorf("%w: SUNAT reporta el RUC %s como %s / %s; solo se aceptan RUC activos y habidos",
			gestiondomain.ErrInvalido, input.RUC, v.Estado, v.Condicion)
	}
	v.Coincide = MismaRazonSocial(v.RazonSocial, input.RazonSocial)
	return &v, nil
}

// VerificacionManual es lo que el superadmin anota tras revisar el RUC en la
// Consulta RUC de SUNAT (e-consultaruc.sunat.gob.pe), que tiene captcha y no
// se consulta de forma automática.
type VerificacionManual struct {
	RazonSocial       string
	Estado            string
	Condicion         string
	TipoContribuyente string
	Actividad         string
	Nota              string
}

// VerificarRUCManual registra la verificación manual del RUC de una solicitud.
func (s *Service) VerificarRUCManual(ctx context.Context, id, actor string, m VerificacionManual) (plataformadomain.Solicitud, error) {
	solicitud, err := s.Repo.Obtener(ctx, id)
	if err != nil {
		return plataformadomain.Solicitud{}, err
	}
	if solicitud.Estado != plataformadomain.SolicitudPendiente {
		return plataformadomain.Solicitud{}, plataformadomain.ErrYaRevisada
	}
	up := func(x string) string { return strings.ToUpper(strings.Join(strings.Fields(x), " ")) }
	v := plataformadomain.VerificacionRUC{
		Fuente: "manual", Encontrado: true,
		RazonSocial: strings.Join(strings.Fields(m.RazonSocial), " "),
		Estado:      up(m.Estado), Condicion: up(m.Condicion), TipoContribuyente: up(m.TipoContribuyente),
		ConsultadoEn: s.now(), VerificadoPor: actor, Nota: strings.TrimSpace(m.Nota),
		PersonaNat: !strings.HasPrefix(solicitud.RUC, "20"),
	}
	if v.Estado == "" || v.Condicion == "" || v.TipoContribuyente == "" {
		return plataformadomain.Solicitud{}, fmt.Errorf("%w: estado, condición y tipo de contribuyente son requeridos", gestiondomain.ErrInvalido)
	}
	if a := strings.TrimSpace(m.Actividad); a != "" {
		v.Actividades = []string{up(a)}
	}
	if v.RazonSocial == "" {
		v.RazonSocial = solicitud.RazonSocial
	}
	v.Categoria = plataformadomain.ClasificarRUC(solicitud.RUC, v.TipoContribuyente)
	v.Coincide = MismaRazonSocial(v.RazonSocial, solicitud.RazonSocial)
	return s.Repo.GuardarVerificacionRUC(ctx, id, v)
}

// MismaRazonSocial compara razones sociales ignorando mayúsculas, puntos,
// tildes y espacios ("Mi Empresa S.A.C." == "MI EMPRESA SAC").
func MismaRazonSocial(a, b string) bool {
	norm := func(x string) string {
		r := strings.NewReplacer("Á", "A", "É", "E", "Í", "I", "Ó", "O", "Ú", "U", "Ñ", "N", "Ü", "U")
		x = r.Replace(strings.ToUpper(x))
		var out strings.Builder
		for _, c := range x {
			if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
				out.WriteRune(c)
			}
		}
		return out.String()
	}
	return norm(a) != "" && norm(a) == norm(b)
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
	if solicitud.EmailVerificadoEn == nil {
		return plataformadomain.Credenciales{}, plataformadomain.ErrCorreoNoVerificado
	}

	password, err := s.newPassword()
	if err != nil {
		return plataformadomain.Credenciales{}, err
	}
	passwordHash, err := platformauth.HashPassword(password)
	if err != nil {
		return plataformadomain.Credenciales{}, fmt.Errorf("hashear password: %w", err)
	}
	empresaID := s.newID()
	adminID := s.newID()

	params := plataformadomain.ProvisionarParams{
		SolicitudID:       solicitud.ID,
		EmpresaID:         empresaID,
		RUC:               solicitud.RUC,
		RazonSocial:       solicitud.RazonSocial,
		DomicilioFiscal:   "Perú",
		Regimen:           solicitud.Regimen,
		AdminID:           adminID,
		AdminEmail:        solicitud.AdminEmail,
		AdminNombre:       solicitud.AdminNombre,
		AdminPasswordHash: passwordHash,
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
		AdminID:       adminID,
		AdminNombre:   solicitud.AdminNombre,
	}, nil
}

func generarTokenVerificacion() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) tokenTTL() time.Duration {
	if s.TokenTTL > 0 {
		return s.TokenTTL
	}
	return 48 * time.Hour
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
