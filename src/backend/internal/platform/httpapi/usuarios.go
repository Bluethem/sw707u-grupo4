package httpapi

// Handlers de usuarios (CU-02). Extraídos de api.go (semana 12).

import (
	"net/http"
	"strings"

	gestionapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/app"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

func (a *API) crearUsuario(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string            `json:"email"`
		Password string            `json:"password"`
		Nombre   string            `json:"nombre"`
		Rol      gestiondomain.Rol `json:"rol"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	usuario, err := a.gestion.CrearUsuario(r.Context(), current.EmpresaID, gestionapp.CrearUsuarioInput{
		ActorID: current.ID,
		Email:   input.Email, Password: input.Password, Nombre: input.Nombre, Rol: input.Rol,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, usuarioResponse(usuario))
}

func (a *API) listarUsuarios(w http.ResponseWriter, r *http.Request) {
	current, _ := platformauth.UserFromContext(r.Context())
	usuarios, err := a.gestion.ListarUsuarios(r.Context(), current.EmpresaID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	response := make([]any, 0, len(usuarios))
	for _, usuario := range usuarios {
		response = append(response, usuarioResponse(usuario))
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *API) actualizarUsuario(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID       string             `json:"id"`
		Email    *string            `json:"email"`
		Password *string            `json:"password"`
		Nombre   *string            `json:"nombre"`
		Rol      *gestiondomain.Rol `json:"rol"`
		Activo   *bool              `json:"activo"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if strings.TrimSpace(input.ID) == "" {
		writeError(w, http.StatusBadRequest, "id requerido")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	usuario, err := a.gestion.ActualizarUsuario(r.Context(), current.EmpresaID, input.ID, gestionapp.ActualizarUsuarioInput{
		ActorID: current.ID,
		Email:   input.Email, Password: input.Password, Nombre: input.Nombre, Rol: input.Rol, Activo: input.Activo,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if input.Password != nil {
		// Restablecer la contraseña cierra las sesiones abiertas de esa persona
		// (salvo la de quien hace el cambio, si se lo hace a sí mismo).
		if _, err := a.sessions.DeleteForUser(r.Context(), usuario.ID, current.Token); err != nil {
			writeDomainError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, usuarioResponse(usuario))
}

func usuarioResponse(usuario gestiondomain.Usuario) map[string]any {
	return map[string]any{
		"id": usuario.ID, "empresa_id": usuario.EmpresaID, "email": usuario.Email,
		"nombre": usuario.Nombre, "rol": usuario.Rol, "activo": usuario.Activo, "creado_en": usuario.CreadoEn,
	}
}
