package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/google/uuid"
)

type SolicitudUsuarioStore interface {
	Crear(ctx context.Context, s plataformadomain.SolicitudUsuario) (plataformadomain.SolicitudUsuario, error)
	Listar(ctx context.Context, empresaID string, estado plataformadomain.EstadoSolicitudUsuario) ([]plataformadomain.SolicitudUsuario, error)
	Obtener(ctx context.Context, empresaID, id string) (plataformadomain.SolicitudUsuario, error)
	Aprobar(ctx context.Context, p plataformadomain.AprobarSolicitudUsuarioParams) (gestiondomain.Usuario, error)
	Rechazar(ctx context.Context, empresaID, id, revisadoPor, motivo string, ahora time.Time) (plataformadomain.SolicitudUsuario, error)
}

type EmpresaFinder interface {
	ObtenerPorRUC(ctx context.Context, ruc string) (gestiondomain.Empresa, error)
}

func (a *API) crearSolicitudDesarrollador(w http.ResponseWriter, r *http.Request) {
	if a.solicitudesUsuario == nil || a.empresas == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		RUC    string `json:"ruc"`
		Nombre string `json:"nombre"`
		Email  string `json:"email"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	nueva := plataformadomain.NuevaSolicitudUsuario{
		RUC: input.RUC, Nombre: input.Nombre, Email: input.Email,
	}.Normalizar()
	if err := nueva.Validar(); err != nil {
		writeDomainError(w, err)
		return
	}
	empresa, err := a.empresas.ObtenerPorRUC(r.Context(), nueva.RUC)
	if errors.Is(err, gestiondomain.ErrNoEncontrado) {
		writeError(w, http.StatusNotFound, "empresa no encontrada")
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if !empresa.Activa {
		writeError(w, http.StatusBadRequest, "la empresa no esta activa")
		return
	}

	solicitud, err := a.solicitudesUsuario.Crear(r.Context(), plataformadomain.SolicitudUsuario{
		ID: uuid.NewString(), EmpresaID: empresa.ID, EmpresaNombre: empresa.RazonSocial,
		EmpresaRUC: empresa.RUC, Nombre: nueva.Nombre, Email: nueva.Email,
		Estado: plataformadomain.SolicitudUsuarioPendiente,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	a.notificarSolicitudDesarrollador(r.Context(), solicitud)
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": solicitud.ID, "estado": solicitud.Estado,
		"mensaje": "Solicitud enviada. El administrador de la empresa la revisará.",
	})
}

func (a *API) listarSolicitudesDesarrollador(w http.ResponseWriter, r *http.Request) {
	if a.solicitudesUsuario == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	solicitudes, err := a.solicitudesUsuario.Listar(
		r.Context(), current.EmpresaID,
		plataformadomain.EstadoSolicitudUsuario(strings.TrimSpace(r.URL.Query().Get("estado"))),
	)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, solicitudes)
}

func (a *API) aprobarSolicitudDesarrollador(w http.ResponseWriter, r *http.Request) {
	if a.solicitudesUsuario == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	id := r.PathValue("id")
	solicitud, err := a.solicitudesUsuario.Obtener(r.Context(), current.EmpresaID, id)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	password, err := platformauth.GenerateTemporaryPassword(12)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	hash, err := platformauth.HashPassword(password)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	usuario, err := a.solicitudesUsuario.Aprobar(r.Context(), plataformadomain.AprobarSolicitudUsuarioParams{
		SolicitudID: solicitud.ID, EmpresaID: solicitud.EmpresaID,
		UsuarioID: uuid.NewString(), Nombre: solicitud.Nombre, Email: solicitud.Email,
		PasswordHash: hash, RevisadoPor: current.ID, Ahora: time.Now().UTC(),
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	a.enviarInvitacionUsuario(r.Context(), current, usuario)
	a.auditarPlataforma(r.Context(), current, "solicitud.aprobar_desarrollador", "solicitud_desarrollador", solicitud.ID, map[string]any{
		"email": solicitud.Email, "empresa_id": solicitud.EmpresaID,
	})
	solicitud.Estado = plataformadomain.SolicitudUsuarioAprobada
	writeJSON(w, http.StatusOK, map[string]any{
		"solicitud": solicitud, "usuario": usuarioResponse(usuario),
		"password_temporal": password,
	})
}

func (a *API) rechazarSolicitudDesarrollador(w http.ResponseWriter, r *http.Request) {
	if a.solicitudesUsuario == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		Motivo string `json:"motivo"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	motivo := strings.TrimSpace(input.Motivo)
	if motivo == "" {
		motivo = "rechazada por el administrador"
	}
	solicitud, err := a.solicitudesUsuario.Rechazar(
		r.Context(), current.EmpresaID, r.PathValue("id"), current.ID, motivo, time.Now().UTC(),
	)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	a.notificarRechazoDesarrollador(r.Context(), solicitud, motivo)
	a.auditarPlataforma(r.Context(), current, "solicitud.rechazar_desarrollador", "solicitud_desarrollador", solicitud.ID, map[string]any{
		"email": solicitud.Email, "motivo": motivo,
	})
	writeJSON(w, http.StatusOK, solicitud)
}

func (a *API) notificarSolicitudDesarrollador(ctx context.Context, solicitud plataformadomain.SolicitudUsuario) {
	if a.notificaciones == nil || a.gestion == nil {
		return
	}
	usuarios, err := a.gestion.ListarUsuarios(ctx, solicitud.EmpresaID)
	if err != nil {
		log.Printf("notificar solicitud desarrollador: listar usuarios: %v", err)
		return
	}
	destinos := make([]string, 0)
	for _, usuario := range usuarios {
		if usuario.Activo && usuario.Rol == gestiondomain.RolAdministrador {
			destinos = append(destinos, usuario.Email)
		}
	}
	if err := a.notificaciones.NotificarSolicitudDesarrollador(ctx, notificaciones.SolicitudDesarrolladorNotificacion{
		ID: solicitud.ID, EmpresaNombre: solicitud.EmpresaNombre,
		Nombre: solicitud.Nombre, Email: solicitud.Email,
	}, destinos); err != nil {
		log.Printf("notificar solicitud desarrollador %s: %v", solicitud.ID, err)
	}
}

func (a *API) notificarRechazoDesarrollador(
	ctx context.Context, solicitud plataformadomain.SolicitudUsuario, motivo string,
) {
	if a.notificaciones == nil {
		return
	}
	if err := a.notificaciones.NotificarRechazoDesarrollador(ctx, notificaciones.SolicitudDesarrolladorNotificacion{
		ID: solicitud.ID, EmpresaNombre: solicitud.EmpresaNombre,
		Nombre: solicitud.Nombre, Email: solicitud.Email,
	}, motivo); err != nil {
		log.Printf("notificar rechazo desarrollador %s: %v", solicitud.ID, err)
	}
}
