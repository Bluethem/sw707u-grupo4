package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/jackc/pgx/v5/pgconn"
)

// GET /api/v1/plataforma/catalogos-sunat?catalogo=03
func (a *API) listarCatalogoSunat(w http.ResponseWriter, r *http.Request) {
	if a.catalogos == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	items, err := a.catalogos.Listar(r.Context(), strings.TrimSpace(r.URL.Query().Get("catalogo")), false)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// POST /api/v1/plataforma/catalogos-sunat
func (a *API) crearItemCatalogoSunat(w http.ResponseWriter, r *http.Request) {
	if a.catalogos == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		Catalogo    string `json:"catalogo"`
		Codigo      string `json:"codigo"`
		Descripcion string `json:"descripcion"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	item, err := a.catalogos.Crear(r.Context(), input.Catalogo, input.Codigo, input.Descripcion, current.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	a.auditarPlataforma(r.Context(), current, "catalogo_sunat.crear", "catalogo_sunat", item.Catalogo+":"+item.Codigo,
		map[string]any{"descripcion": item.Descripcion})
	writeJSON(w, http.StatusCreated, item)
}

// PATCH /api/v1/plataforma/catalogos-sunat/{catalogo}/{codigo}
func (a *API) actualizarItemCatalogoSunat(w http.ResponseWriter, r *http.Request) {
	if a.catalogos == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		Descripcion *string `json:"descripcion"`
		Habilitado  *bool   `json:"habilitado"`
		Orden       *int    `json:"orden"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	catalogo, codigo := r.PathValue("catalogo"), r.PathValue("codigo")
	item, err := a.catalogos.Actualizar(r.Context(), catalogo, codigo, postgres.CambioItemCatalogo{
		Descripcion: input.Descripcion, Habilitado: input.Habilitado, Orden: input.Orden,
	}, current.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	detalle := map[string]any{}
	if input.Habilitado != nil {
		detalle["habilitado"] = *input.Habilitado
	}
	if input.Descripcion != nil {
		detalle["descripcion"] = *input.Descripcion
	}
	if input.Orden != nil {
		detalle["orden"] = *input.Orden
	}
	a.auditarPlataforma(r.Context(), current, "catalogo_sunat.actualizar", "catalogo_sunat", catalogo+":"+codigo, detalle)
	writeJSON(w, http.StatusOK, item)
}

// DELETE /api/v1/plataforma/catalogos-sunat/{catalogo}/{codigo}
func (a *API) eliminarItemCatalogoSunat(w http.ResponseWriter, r *http.Request) {
	if a.catalogos == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	catalogo, codigo := r.PathValue("catalogo"), r.PathValue("codigo")
	if err := a.catalogos.Eliminar(r.Context(), catalogo, codigo); err != nil {
		writeDomainError(w, err)
		return
	}
	a.auditarPlataforma(r.Context(), current, "catalogo_sunat.eliminar", "catalogo_sunat", catalogo+":"+codigo, nil)
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/v1/catalogos-sunat: lo habilitado por la plataforma, para que cada
// empresa elija entre esas opciones.
func (a *API) catalogosSunatHabilitados(w http.ResponseWriter, r *http.Request) {
	if a.catalogos == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	items, err := a.catalogos.Listar(r.Context(), "", true)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	type opcion struct {
		Codigo      string `json:"codigo"`
		Descripcion string `json:"descripcion"`
		Valor       string `json:"valor"`
	}
	unidades, afectaciones, motivos := []opcion{}, []opcion{}, []opcion{}
	for _, i := range items {
		if !i.Soportado {
			continue
		}
		valor := i.Codigo
		if i.Valor != nil {
			valor = *i.Valor
		}
		o := opcion{Codigo: i.Codigo, Descripcion: i.Descripcion, Valor: valor}
		switch i.Catalogo {
		case postgres.CatalogoUnidades:
			unidades = append(unidades, o)
		case postgres.CatalogoMotivosNC:
			motivos = append(motivos, o)
		default:
			afectaciones = append(afectaciones, o)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"unidades": unidades, "afectaciones": afectaciones, "motivos_nota_credito": motivos})
}

// GET /api/v1/plataforma/parametros
func (a *API) listarParametros(w http.ResponseWriter, r *http.Request) {
	if a.catalogos == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	params, err := a.catalogos.Parametros(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, params)
}

// PATCH /api/v1/plataforma/parametros/{clave}
func (a *API) actualizarParametro(w http.ResponseWriter, r *http.Request) {
	if a.catalogos == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		Valor string `json:"valor"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	clave := r.PathValue("clave")
	p, err := a.catalogos.ActualizarParametro(r.Context(), clave, input.Valor, current.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	a.auditarPlataforma(r.Context(), current, "parametro.actualizar", "parametro", clave, map[string]any{"valor": p.Valor})
	writeJSON(w, http.StatusOK, p)
}

// GET /api/v1/usuarios/limite-cajeros (administrador de la empresa)
func (a *API) limiteCajerosEmpresa(w http.ResponseWriter, r *http.Request) {
	if a.catalogos == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	max, activos, err := a.catalogos.LimiteCajeros(r.Context(), current.EmpresaID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"max_cajeros": max, "cajeros_activos": activos})
}

// El trigger de la base rechaza el cajero que supera el límite de la empresa.
func esLimiteCajeros(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "P0001" && strings.HasPrefix(pgErr.Message, "limite_cajeros:")
}

func mensajeLimiteCajeros(err error) string {
	var pgErr *pgconn.PgError
	errors.As(err, &pgErr)
	return "límite de cajeros alcanzado: " + strings.TrimSpace(strings.TrimPrefix(pgErr.Message, "limite_cajeros:")) +
		". Pide al administrador de la plataforma ampliar el límite o desactiva otro cajero"
}
