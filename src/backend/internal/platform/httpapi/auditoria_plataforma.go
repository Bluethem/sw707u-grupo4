package httpapi

import (
	"context"
	"log"
	"net/http"
	"strconv"

	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/google/uuid"
)

type AuditoriaPlataformaStore interface {
	Registrar(ctx context.Context, registro plataformadomain.AuditoriaPlataforma) error
	Listar(ctx context.Context, limit int) ([]plataformadomain.AuditoriaPlataforma, error)
}

func (a *API) listarAuditoriaPlataforma(w http.ResponseWriter, r *http.Request) {
	if a.auditoriaPlataforma == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	registros, err := a.auditoriaPlataforma.Listar(r.Context(), limit)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, registros)
}

func (a *API) auditarPlataforma(
	ctx context.Context, actor platformauth.User, accion, entidad, entidadID string, detalle map[string]any,
) {
	if a.auditoriaPlataforma == nil {
		return
	}
	email := ""
	if a.platformAdmins != nil {
		if admin, err := a.platformAdmins.ObtenerPorID(ctx, actor.ID); err == nil && admin != nil {
			email = admin.Email
		}
	}
	if email == "" && actor.EmpresaID != "" && a.usuarios != nil {
		// Administrador de una empresa (p. ej. en Consulta RUC): se registra quién y de qué empresa.
		if u, err := a.usuarios.Obtener(ctx, actor.EmpresaID, actor.ID); err == nil {
			email = u.Email
		}
		if detalle == nil {
			detalle = map[string]any{}
		}
		detalle["empresa_id"] = actor.EmpresaID
		detalle["rol"] = actor.Rol
	}
	if err := a.auditoriaPlataforma.Registrar(ctx, plataformadomain.AuditoriaPlataforma{
		ID: uuid.NewString(), ActorID: actor.ID, ActorEmail: email,
		Accion: accion, Entidad: entidad, EntidadID: entidadID, Detalle: detalle,
	}); err != nil {
		log.Printf("auditoria plataforma: %v", err)
	}
}
