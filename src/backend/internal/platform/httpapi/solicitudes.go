package httpapi

import (
	"net/http"

	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

func (a *API) crearSolicitudAcceso(w http.ResponseWriter, r *http.Request) {
	if a.solicitudes == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		RUC         string `json:"ruc"`
		RazonSocial string `json:"razon_social"`
		AdminNombre string `json:"admin_nombre"`
		AdminEmail  string `json:"admin_email"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	solicitud, err := a.solicitudes.Crear(r.Context(), plataformadomain.NuevaSolicitud{
		RUC: input.RUC, RazonSocial: input.RazonSocial,
		AdminNombre: input.AdminNombre, AdminEmail: input.AdminEmail,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": solicitud.ID, "estado": solicitud.Estado,
		"mensaje": "Solicitud recibida. Revisaremos los datos y te contactaremos.",
	})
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
	writeJSON(w, http.StatusOK, solicitud)
}
