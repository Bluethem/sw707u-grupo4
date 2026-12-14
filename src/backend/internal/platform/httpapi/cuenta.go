package httpapi

// "Mi cuenta": lo que cualquier usuario autenticado puede cambiar de sí mismo.

import (
	"net/http"
	"strings"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

// PATCH /api/v1/auth/me — solo el nombre; el rol, el estado y el correo los
// cambia un administrador desde /api/v1/usuarios.
func (a *API) actualizarPerfil(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Nombre string `json:"nombre"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	if current.Rol == platformauth.RolSuperadmin && current.EmpresaID == "" {
		if a.platformAdmins == nil {
			writeError(w, http.StatusInternalServerError, "error interno")
			return
		}
		admin, err := a.platformAdmins.ObtenerPorID(r.Context(), current.ID)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		if admin == nil {
			writeError(w, http.StatusNotFound, "cuenta no encontrada")
			return
		}
		nombre := strings.TrimSpace(input.Nombre)
		if nombre == "" {
			writeError(w, http.StatusBadRequest, "el nombre no puede quedar vacio")
			return
		}
		admin.Nombre = nombre
		if err := a.platformAdmins.Actualizar(r.Context(), *admin); err != nil {
			writeDomainError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, platformAdminResponse(*admin))
		return
	}
	usuario, err := a.gestion.Usuarios().ActualizarPerfil(r.Context(), current.EmpresaID, current.ID, input.Nombre)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, usuarioResponse(usuario))
}

