package httpapi

// Handlers de usuarios (CU-02). Extraídos de api.go (semana 12).

import (
	"context"
	"log"
	"net/http"
	"strings"

	gestionapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/app"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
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
	if !puedeAsignarRol(current.Rol, input.Rol) {
		writeError(w, http.StatusForbidden, "no puedes crear usuarios con ese rol")
		return
	}
	usuario, err := a.gestion.CrearUsuario(r.Context(), current.EmpresaID, gestionapp.CrearUsuarioInput{
		ActorID: current.ID,
		Email:   input.Email, Password: input.Password, Nombre: input.Nombre, Rol: input.Rol,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	a.enviarInvitacionUsuario(r.Context(), current, usuario)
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
	actual, err := a.usuarios.Obtener(r.Context(), current.EmpresaID, input.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if !puedeGestionarUsuario(current.Rol, actual.Rol) {
		writeError(w, http.StatusForbidden, "no puedes gestionar a ese usuario")
		return
	}
	if input.Rol != nil && !puedeAsignarRol(current.Rol, *input.Rol) {
		writeError(w, http.StatusForbidden, "no puedes asignar ese rol")
		return
	}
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

func (a *API) enviarInvitacionUsuario(ctx context.Context, actor platformauth.User, usuario gestiondomain.Usuario) {
	if a.notificaciones == nil {
		return
	}
	empresa, err := a.gestion.ObtenerEmpresa(ctx, usuario.EmpresaID)
	if err != nil {
		log.Printf("invitacion: no se pudo leer empresa %s: %v", usuario.EmpresaID, err)
		return
	}
	if err := a.notificaciones.Invitar(ctx, notificaciones.InvitarParams{
		EmpresaID: empresa.ID, EmpresaNombre: empresa.RazonSocial,
		UsuarioID: usuario.ID, Nombre: usuario.Nombre, Email: usuario.Email,
		Rol: string(usuario.Rol), ActorID: actor.ID,
	}); err != nil {
		log.Printf("invitacion: usuario %s: %v", usuario.ID, err)
	}
}

func platformAdminResponse(admin plataformadomain.Admin) map[string]any {
	return map[string]any{
		"id": admin.ID, "empresa_id": "", "email": admin.Email,
		"nombre": admin.Nombre, "rol": platformauth.RolSuperadmin,
		"activo": admin.Activo, "creado_en": admin.CreadoEn,
	}
}

// puedeAsignarRol limita qué roles puede crear o asignar cada actor. El
// administrador de una empresa no puede crear ni asignar superadmins; ese rol
// queda reservado a otra persona con ese mismo rol.
func puedeAsignarRol(actorRol string, rol gestiondomain.Rol) bool {
	if actorRol != platformauth.RolAdministrador {
		return false
	}
	// superadmin es una identidad de plataforma, no un rol de tenant. Los
	// roles desconocidos pasan para que la validación de dominio responda 400.
	return string(rol) != platformauth.RolSuperadmin
}

// puedeGestionarUsuario: los usuarios de plataforma ya no viven en la tabla
// de usuarios, así que el admin de un tenant puede gestionar a todos los
// usuarios de su empresa.
func puedeGestionarUsuario(actorRol string, _ gestiondomain.Rol) bool {
	return actorRol == platformauth.RolAdministrador
}
