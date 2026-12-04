package httpapi

// "Mi cuenta": lo que cualquier usuario autenticado puede cambiar de sí mismo.

import (
	"net/http"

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
	usuario, err := a.gestion.Usuarios().ActualizarPerfil(r.Context(), current.EmpresaID, current.ID, input.Nombre)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, usuarioResponse(usuario))
}

// POST /api/v1/auth/password — exige la contraseña actual y cierra las demás
// sesiones del usuario; la sesión desde la que se cambia sigue abierta.
func (a *API) cambiarPassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		PasswordActual string `json:"password_actual"`
		PasswordNueva  string `json:"password_nueva"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	if err := a.gestion.Usuarios().CambiarPassword(
		r.Context(), current.EmpresaID, current.ID, input.PasswordActual, input.PasswordNueva,
	); err != nil {
		writeDomainError(w, err)
		return
	}
	cerradas, err := a.sessions.DeleteForUser(r.Context(), current.ID, current.Token)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"sesiones_cerradas": cerradas})
}
