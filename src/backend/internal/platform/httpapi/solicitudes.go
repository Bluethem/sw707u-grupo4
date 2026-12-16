package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

func (a *API) crearSolicitudAcceso(w http.ResponseWriter, r *http.Request) {
	if a.solicitudes == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		RUC              string `json:"ruc"`
		RazonSocial      string `json:"razon_social"`
		AdminNombre      string `json:"admin_nombre"`
		AdminEmail       string `json:"admin_email"`
		AceptaPrivacidad bool   `json:"acepta_privacidad"`
		Regimen          string `json:"regimen"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	solicitud, token, err := a.solicitudes.Crear(r.Context(), plataformadomain.NuevaSolicitud{
		RUC: input.RUC, RazonSocial: input.RazonSocial,
		AdminNombre: input.AdminNombre, AdminEmail: input.AdminEmail,
		AceptaPrivacidad: input.AceptaPrivacidad, Regimen: input.Regimen,
	})
	var sinNegocio *plataformadomain.ErrRUCSinNegocio
	if errors.As(err, &sinNegocio) {
		// La interfaz muestra cómo habilitar el RUC para facturar.
		v := sinNegocio.Verificacion
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": err.Error(), "codigo": "ruc_sin_negocio",
			"ruc": map[string]any{
				"razon_social": v.RazonSocial, "estado": v.Estado, "condicion": v.Condicion,
				"tipo_contribuyente": v.TipoContribuyente, "fuente": v.Fuente,
			},
		})
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	a.enviarVerificacionSolicitud(r.Context(), solicitud, token)
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": solicitud.ID, "estado": solicitud.Estado,
		"mensaje": "Te enviamos un correo a " + solicitud.AdminEmail +
			". Confirma tu dirección con el enlace para que revisemos la solicitud.",
	})
}

// verificarCorreoSolicitud confirma el correo del solicitante; recién entonces
// la solicitud se notifica a los superadmins.
func (a *API) verificarCorreoSolicitud(w http.ResponseWriter, r *http.Request) {
	if a.solicitudes == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	solicitud, err := a.solicitudes.VerificarCorreo(r.Context(), input.Token)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	a.notificarNuevaSolicitud(r.Context(), solicitud)
	writeJSON(w, http.StatusOK, map[string]any{
		"id": solicitud.ID, "razon_social": solicitud.RazonSocial,
		"mensaje": "Correo confirmado. Revisaremos la solicitud y te avisaremos por este medio.",
	})
}

func (a *API) enviarVerificacionSolicitud(ctx context.Context, solicitud plataformadomain.Solicitud, token string) {
	vigencia := solicitud.TokenExpira.Sub(solicitud.CreadoEn)
	if vigencia <= 0 {
		vigencia = 48 * time.Hour
	}
	if a.notificaciones == nil {
		// Sin correo configurado (desarrollo): el enlace queda en el log de la API.
		log.Printf("solicitud %s: correo deshabilitado; enlace de verificación para %s: %s",
			solicitud.ID, solicitud.AdminEmail, notificaciones.URLVerificacion(a.frontendURL, token))
		return
	}
	if err := a.notificaciones.EnviarVerificacionSolicitud(ctx, notificaciones.SolicitudNotificacion{
		ID: solicitud.ID, RazonSocial: solicitud.RazonSocial, RUC: solicitud.RUC,
		AdminNombre: solicitud.AdminNombre, AdminEmail: solicitud.AdminEmail,
	}, token, vigencia); err != nil {
		log.Printf("verificacion solicitud %s: %v", solicitud.ID, err)
	}
}

func (a *API) listarSolicitudesAcceso(w http.ResponseWriter, r *http.Request) {
	if a.solicitudes == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	solicitudes, err := a.solicitudes.Listar(r.Context(), r.URL.Query().Get("estado"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, solicitudes)
}

func (a *API) aprobarSolicitudAcceso(w http.ResponseWriter, r *http.Request) {
	if a.solicitudes == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	credenciales, err := a.solicitudes.Aprobar(r.Context(), r.PathValue("id"), current.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if a.notificaciones != nil {
		if err := a.notificaciones.Invitar(r.Context(), notificaciones.InvitarParams{
			EmpresaID: credenciales.EmpresaID, EmpresaNombre: credenciales.RazonSocial,
			UsuarioID: credenciales.AdminID, Nombre: credenciales.AdminNombre,
			Email: credenciales.AdminEmail, Rol: "administrador", ActorID: current.ID,
		}); err != nil {
			log.Printf("invitacion admin %s: %v", credenciales.AdminEmail, err)
		}
	}
	a.auditarPlataforma(r.Context(), current, "solicitud.aprobar_empresa", "solicitud_acceso", r.PathValue("id"), map[string]any{
		"empresa_id": credenciales.EmpresaID, "ruc": credenciales.RUC,
	})
	writeJSON(w, http.StatusOK, credenciales)
}

func (a *API) rechazarSolicitudAcceso(w http.ResponseWriter, r *http.Request) {
	if a.solicitudes == nil {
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
	solicitud, err := a.solicitudes.Rechazar(r.Context(), r.PathValue("id"), current.ID, input.Motivo)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if a.notificaciones != nil {
		if err := a.notificaciones.NotificarRechazo(r.Context(), notificaciones.SolicitudNotificacion{
			ID: solicitud.ID, RazonSocial: solicitud.RazonSocial,
			RUC: solicitud.RUC, AdminNombre: solicitud.AdminNombre, AdminEmail: solicitud.AdminEmail,
		}, solicitud.MotivoRechazo); err != nil {
			log.Printf("notificar rechazo %s: %v", solicitud.AdminEmail, err)
		}
	}
	a.auditarPlataforma(r.Context(), current, "solicitud.rechazar_empresa", "solicitud_acceso", solicitud.ID, map[string]any{
		"motivo": solicitud.MotivoRechazo,
	})
	writeJSON(w, http.StatusOK, solicitud)
}

func (a *API) notificarNuevaSolicitud(ctx context.Context, solicitud plataformadomain.Solicitud) {
	if a.notificaciones == nil || a.platformAdmins == nil {
		return
	}
	admins, err := a.platformAdmins.ListarActivos(ctx)
	if err != nil {
		log.Printf("notificar solicitud: listar superadmins: %v", err)
		return
	}
	destinos := make([]string, 0, len(admins))
	for _, admin := range admins {
		destinos = append(destinos, admin.Email)
	}
	if err := a.notificaciones.NotificarSolicitud(ctx, notificaciones.SolicitudNotificacion{
		ID: solicitud.ID, RazonSocial: solicitud.RazonSocial, RUC: solicitud.RUC,
		AdminNombre: solicitud.AdminNombre, AdminEmail: solicitud.AdminEmail,
	}, destinos); err != nil {
		log.Printf("notificar solicitud %s: %v", solicitud.ID, err)
	}
}
