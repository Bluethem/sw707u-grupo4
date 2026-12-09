package httpapi

import (
	"errors"
	"net/http"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
)

func (a *API) consultarInvitacion(w http.ResponseWriter, r *http.Request) {
	if a.notificaciones == nil {
		writeError(w, http.StatusNotFound, "invitacion no disponible")
		return
	}
	inv, err := a.notificaciones.ConsultarInvitacion(r.Context(), r.PathValue("token"))
	if errors.Is(err, notificaciones.ErrInvitacionInvalida) {
		writeError(w, http.StatusBadRequest, "invitacion invalida o vencida")
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"email": inv.Email, "nombre": inv.Nombre,
		"empresa": inv.EmpresaNombre, "rol": inv.Rol,
		"expira_en": inv.ExpiraEn,
	})
}

func (a *API) aceptarInvitacion(w http.ResponseWriter, r *http.Request) {
	if a.notificaciones == nil {
		writeError(w, http.StatusNotFound, "invitacion no disponible")
		return
	}
	var input struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	inv, err := a.notificaciones.Aceptar(r.Context(), r.PathValue("token"), input.Password)
	if errors.Is(err, notificaciones.ErrPasswordCorta) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if errors.Is(err, notificaciones.ErrInvitacionInvalida) {
		writeError(w, http.StatusBadRequest, "invitacion invalida o vencida")
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	// Si el usuario tenía una sesión abierta con la contraseña temporal, se
	// cierra: la nueva contraseña es la única válida.
	_, _ = a.sessions.DeleteForUser(r.Context(), inv.UsuarioID, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"email": inv.Email, "rol": inv.Rol,
		"mensaje": "Contraseña creada. Ya puedes iniciar sesión.",
	})
}
