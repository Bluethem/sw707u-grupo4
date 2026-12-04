package httpapi

// Bitácora de auditoría (solo admin): GET /api/v1/auditoria.

import (
	"net/http"
	"strconv"
	"time"

	gestionapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/app"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

// Las fechas del filtro son días de Perú (UTC-5, sin horario de verano).
var zonaPeru = time.FixedZone("PET", -5*60*60)

// registrarLogin anota un inicio de sesión, correcto o fallido, de un usuario
// que existe. Los correos desconocidos no se anotan: no tienen empresa.
func (a *API) registrarLogin(r *http.Request, u gestiondomain.Usuario, accion, motivo string) {
	detalle := map[string]any{"email": u.Email}
	if motivo != "" {
		detalle["motivo"] = motivo
	}
	a.gestion.Auditoria().Registrar(r.Context(), gestiondomain.Evento{
		EmpresaID: u.EmpresaID, ActorID: u.ID, Accion: accion,
		RecursoTipo: gestiondomain.RecursoUsuario, RecursoID: u.ID, Detalle: detalle,
	})
}

func (a *API) listarAuditoria(w http.ResponseWriter, r *http.Request) {
	current, _ := platformauth.UserFromContext(r.Context())
	q := r.URL.Query()
	filtro := gestionapp.FiltroAuditoria{
		EmpresaID: current.EmpresaID,
		Accion:    q.Get("accion"),
		ActorID:   q.Get("actor_id"),
	}
	var ok bool
	if filtro.Limit, ok = enteroQuery(w, q.Get("limit"), "limit"); !ok {
		return
	}
	if filtro.Offset, ok = enteroQuery(w, q.Get("offset"), "offset"); !ok {
		return
	}
	if v := q.Get("desde"); v != "" {
		d, err := time.ParseInLocation("2006-01-02", v, zonaPeru)
		if err != nil {
			writeError(w, http.StatusBadRequest, "desde invalido (use AAAA-MM-DD)")
			return
		}
		filtro.Desde = d
	}
	if v := q.Get("hasta"); v != "" {
		d, err := time.ParseInLocation("2006-01-02", v, zonaPeru)
		if err != nil {
			writeError(w, http.StatusBadRequest, "hasta invalido (use AAAA-MM-DD)")
			return
		}
		filtro.Hasta = d.AddDate(0, 0, 1) // el día "hasta" se incluye completo
	}

	eventos, total, err := a.gestion.Auditoria().Listar(r.Context(), filtro)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]any, 0, len(eventos))
	for _, e := range eventos {
		items = append(items, map[string]any{
			"id": e.ID, "creado_en": e.CreadoEn, "accion": e.Accion,
			"recurso_tipo": e.RecursoTipo, "recurso_id": e.RecursoID, "detalle": e.Detalle,
			"actor": map[string]any{"id": e.ActorID, "nombre": e.ActorNombre, "email": e.ActorEmail},
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func enteroQuery(w http.ResponseWriter, valor, nombre string) (int, bool) {
	if valor == "" {
		return 0, true
	}
	n, err := strconv.Atoi(valor)
	if err != nil || n < 0 {
		writeError(w, http.StatusBadRequest, nombre+" invalido")
		return 0, false
	}
	return n, true
}
