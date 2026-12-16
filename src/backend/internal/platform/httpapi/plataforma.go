package httpapi

import (
	"context"
	"log"
	"net/http"
	"strings"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

type PlataformaStore interface {
	ListarEmpresas(ctx context.Context) ([]plataformadomain.EmpresaResumen, error)
	ActualizarEmpresaActiva(ctx context.Context, id string, activa bool) error
	ListarUsuarios(ctx context.Context, empresaID, q string) ([]plataformadomain.UsuarioResumen, error)
	ObtenerUsuarioPorID(ctx context.Context, id string) (gestiondomain.Usuario, error)
	ActualizarUsuarioActivo(ctx context.Context, id string, activo bool) error
	ActualizarPasswordHash(ctx context.Context, id, hash string) error
}

func (a *API) listarEmpresasPlataforma(w http.ResponseWriter, r *http.Request) {
	if a.plataforma == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	empresas, err := a.plataforma.ListarEmpresas(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, empresas)
}

func (a *API) actualizarEmpresaPlataforma(w http.ResponseWriter, r *http.Request) {
	if a.plataforma == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		Activa *bool `json:"activa"`
		// MaxCajeros: 0 = sin límite.
		MaxCajeros *int `json:"max_cajeros"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Activa == nil && input.MaxCajeros == nil {
		writeError(w, http.StatusBadRequest, "activa o max_cajeros es requerido")
		return
	}
	id := r.PathValue("id")
	current, _ := platformauth.UserFromContext(r.Context())
	respuesta := map[string]any{"id": id}
	if input.MaxCajeros != nil {
		if a.catalogos == nil {
			writeError(w, http.StatusInternalServerError, "error interno")
			return
		}
		if err := a.catalogos.FijarLimiteCajeros(r.Context(), id, *input.MaxCajeros); err != nil {
			writeDomainError(w, err)
			return
		}
		a.auditarPlataforma(r.Context(), current, "empresa.limite_cajeros", "empresa", id,
			map[string]any{"max_cajeros": *input.MaxCajeros})
		respuesta["max_cajeros"] = *input.MaxCajeros
	}
	if input.Activa != nil {
		if err := a.plataforma.ActualizarEmpresaActiva(r.Context(), id, *input.Activa); err != nil {
			writeDomainError(w, err)
			return
		}
		if !*input.Activa {
			// Cerrar las sesiones abiertas del tenant: el login ya bloquea empresas
			// inactivas, pero las sesiones existentes deben caer también.
			if usuarios, err := a.plataforma.ListarUsuarios(r.Context(), id, ""); err == nil {
				for _, usuario := range usuarios {
					_, _ = a.sessions.DeleteForUser(r.Context(), usuario.ID, "")
				}
			}
		}
		log.Printf("plataforma: empresa %s activa=%v", id, *input.Activa)
		a.auditarPlataforma(r.Context(), current, "empresa.actualizar", "empresa", id, map[string]any{"activa": *input.Activa})
		respuesta["activa"] = *input.Activa
	}
	writeJSON(w, http.StatusOK, respuesta)
}

func (a *API) listarUsuariosPlataforma(w http.ResponseWriter, r *http.Request) {
	if a.plataforma == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	usuarios, err := a.plataforma.ListarUsuarios(
		r.Context(), strings.TrimSpace(r.URL.Query().Get("empresa_id")),
		strings.TrimSpace(r.URL.Query().Get("q")),
	)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, usuarios)
}

func (a *API) actualizarUsuarioPlataforma(w http.ResponseWriter, r *http.Request) {
	if a.plataforma == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		Activo *bool `json:"activo"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Activo == nil {
		writeError(w, http.StatusBadRequest, "activo es requerido")
		return
	}
	id := r.PathValue("id")
	if err := a.plataforma.ActualizarUsuarioActivo(r.Context(), id, *input.Activo); err != nil {
		writeDomainError(w, err)
		return
	}
	log.Printf("plataforma: usuario %s activo=%v", id, *input.Activo)
	current, _ := platformauth.UserFromContext(r.Context())
	a.auditarPlataforma(r.Context(), current, "usuario.actualizar", "usuario", id, map[string]any{"activo": *input.Activo})
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "activo": *input.Activo})
}

func (a *API) resetPasswordUsuarioPlataforma(w http.ResponseWriter, r *http.Request) {
	if a.plataforma == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	usuario, err := a.plataforma.ObtenerUsuarioPorID(r.Context(), r.PathValue("id"))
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
	if err := a.plataforma.ActualizarPasswordHash(r.Context(), usuario.ID, hash); err != nil {
		writeDomainError(w, err)
		return
	}
	closed, _ := a.sessions.DeleteForUser(r.Context(), usuario.ID, "")
	current, _ := platformauth.UserFromContext(r.Context())
	a.enviarInvitacionUsuario(r.Context(), current, usuario)
	log.Printf("plataforma: reset password usuario %s (%s)", usuario.ID, usuario.Email)
	a.auditarPlataforma(r.Context(), current, "usuario.reset_password", "usuario", usuario.ID, map[string]any{
		"email": usuario.Email,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"id": usuario.ID, "email": usuario.Email,
		"password_temporal": password, "sesiones_cerradas": closed,
		"invitacion_enviada": a.notificaciones != nil,
	})
}
