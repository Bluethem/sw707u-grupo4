package httpapi

// Derechos ARCO de los clientes de una empresa (Ley 29733 y su reglamento,
// DS 003-2013-JUS): acceso (exportar) y cancelación (anonimizar).

import (
	"context"
	"net/http"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

type DatosPersonalesStore interface {
	Exportar(ctx context.Context, empresaID, clienteID string) (postgres.ExportacionDatos, error)
	Anonimizar(ctx context.Context, empresaID, clienteID string) (int, error)
}

func (a *API) exportarDatosCliente(w http.ResponseWriter, r *http.Request) {
	if a.datosPersonales == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	datos, err := a.datosPersonales.Exportar(r.Context(), current.EmpresaID, r.PathValue("id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	a.registrarARCO(r, current, gestiondomain.AccionClienteDatosExportados, datos.Cliente.ID, nil)
	w.Header().Set("Content-Disposition", `attachment; filename="datos-personales-`+datos.Cliente.ID+`.json"`)
	writeJSON(w, http.StatusOK, map[string]any{
		"titular": clienteResponse(datos.Cliente), "comprobantes": datos.Comprobantes,
		"generado_en": datos.GeneradoEn,
		"nota":        "Los comprobantes electrónicos se conservan por obligación tributaria (art. 87 del Código Tributario).",
	})
}

func (a *API) anonimizarCliente(w http.ResponseWriter, r *http.Request) {
	if a.datosPersonales == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	id := r.PathValue("id")
	retenidos, err := a.datosPersonales.Anonimizar(r.Context(), current.EmpresaID, id)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	a.registrarARCO(r, current, gestiondomain.AccionClienteAnonimizado, id, map[string]any{"comprobantes_retenidos": retenidos})
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "comprobantes_retenidos": retenidos,
		"mensaje": "Datos del cliente anonimizados. Los comprobantes emitidos se conservan por obligación tributaria.",
	})
}

func (a *API) registrarARCO(r *http.Request, current platformauth.User, accion, clienteID string, detalle map[string]any) {
	if a.gestion == nil {
		return
	}
	if detalle == nil {
		detalle = map[string]any{}
	}
	a.gestion.Auditoria().Registrar(r.Context(), gestiondomain.Evento{
		EmpresaID: current.EmpresaID, ActorID: current.ID, Accion: accion,
		RecursoTipo: gestiondomain.RecursoCliente, RecursoID: clienteID, Detalle: detalle,
	})
}
