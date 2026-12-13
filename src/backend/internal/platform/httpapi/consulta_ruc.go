package httpapi

// Administración de la consulta RUC (solo superadmin): proveedores externos,
// padrón local, prueba de consultas y verificación manual de solicitudes.

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/consultaruc"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	plataformaapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/app"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

type ConsultaRUCAdmin interface {
	Listar(ctx context.Context) ([]postgres.ProveedorRUC, error)
	Actualizar(ctx context.Context, id, actor string, cambio postgres.CambioProveedor) (postgres.ProveedorRUC, error)
	Probar(ctx context.Context, id, ruc string) (plataformadomain.VerificacionRUC, error)
	EstadoPadron(ctx context.Context) (postgres.EstadoPadron, error)
	Uso(ctx context.Context, dias int) ([]postgres.UsoDiario, error)
	ConsultarRUCCliente(ctx context.Context, ruc string) (postgres.DocumentoCliente, error)
	ConsultarDNI(ctx context.Context, dni string) (postgres.DocumentoCliente, error)
}

// URL pública de la Consulta RUC de SUNAT, para la verificación manual.
const urlConsultaRUCSunat = "https://e-consultaruc.sunat.gob.pe/cl-ti-itmrconsruc/FrameCriterioBusquedaWeb.jsp"

func (a *API) obtenerConsultaRUC(w http.ResponseWriter, r *http.Request) {
	if a.consultaRUC == nil {
		writeError(w, http.StatusInternalServerError, "consulta RUC no configurada")
		return
	}
	proveedores, err := a.consultaRUC.Listar(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	padron, err := a.consultaRUC.EstadoPadron(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	uso, err := a.consultaRUC.Uso(r.Context(), 30)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"proveedores": proveedores, "padron": padron, "consulta_sunat_url": urlConsultaRUCSunat, "uso": uso,
		"rucs_demo": rucsDemo(),
	})
}

func (a *API) actualizarProveedorRUC(w http.ResponseWriter, r *http.Request) {
	if a.consultaRUC == nil {
		writeError(w, http.StatusInternalServerError, "consulta RUC no configurada")
		return
	}
	var input struct {
		Activo    *bool   `json:"activo"`
		Prioridad *int    `json:"prioridad"`
		Token     *string `json:"token"`
		// CupoMensual y LimiteDiario: 0 quita el límite.
		CupoMensual  *int `json:"cupo_mensual"`
		LimiteDiario *int `json:"limite_diario"`
		// Consumo visto en la web del proveedor (anotado a mano).
		ReportadoTotal    *int `json:"reportado_total"`
		ReportadoRestante *int `json:"reportado_restante"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	id := r.PathValue("id")
	p, err := a.consultaRUC.Actualizar(r.Context(), id, current.ID, postgres.CambioProveedor{
		Activo: input.Activo, Prioridad: input.Prioridad, Token: input.Token, CupoMensual: input.CupoMensual,
		LimiteDiario: input.LimiteDiario, ReportadoTotal: input.ReportadoTotal, ReportadoRestante: input.ReportadoRestante,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	detalle := map[string]any{}
	if input.Activo != nil {
		detalle["activo"] = *input.Activo
	}
	if input.Prioridad != nil {
		detalle["prioridad"] = *input.Prioridad
	}
	if input.CupoMensual != nil {
		detalle["cupo_mensual"] = *input.CupoMensual
	}
	if input.LimiteDiario != nil {
		detalle["limite_diario"] = *input.LimiteDiario
	}
	if input.ReportadoRestante != nil {
		detalle["reportado_restante"] = *input.ReportadoRestante
	}
	if input.Token != nil {
		// Nunca el token: solo si se cambió o se quitó.
		detalle["token"] = map[bool]string{true: "reemplazado", false: "eliminado"}[strings.TrimSpace(*input.Token) != ""]
	}
	a.auditarPlataforma(r.Context(), current, "consulta_ruc.proveedor_actualizado", "ruc_proveedor", id, detalle)
	writeJSON(w, http.StatusOK, p)
}

func (a *API) probarConsultaRUC(w http.ResponseWriter, r *http.Request) {
	if a.consultaRUC == nil {
		writeError(w, http.StatusInternalServerError, "consulta RUC no configurada")
		return
	}
	var input struct {
		RUC       string `json:"ruc"`
		Proveedor string `json:"proveedor"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	ruc := strings.TrimSpace(input.RUC)
	if len(ruc) != 11 {
		writeError(w, http.StatusBadRequest, "RUC inválido: deben ser 11 dígitos")
		return
	}
	v, err := a.consultaRUC.Probar(r.Context(), input.Proveedor, ruc)
	if errors.Is(err, plataformadomain.ErrPadronNoDisponible) {
		writeError(w, http.StatusConflict, "no hay padrón importado ni proveedor que responda")
		return
	}
	if errors.Is(err, consultaruc.ErrLimiteLocal) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": err.Error()})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	v.Categoria = plataformadomain.ClasificarRUC(ruc, v.TipoContribuyente)
	writeJSON(w, http.StatusOK, map[string]any{"resultado": v, "apta": v.Apta()})
}

func (a *API) verificarRUCManual(w http.ResponseWriter, r *http.Request) {
	if a.solicitudes == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		RazonSocial       string `json:"razon_social"`
		Estado            string `json:"estado"`
		Condicion         string `json:"condicion"`
		TipoContribuyente string `json:"tipo_contribuyente"`
		Actividad         string `json:"actividad"`
		Nota              string `json:"nota"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	id := r.PathValue("id")
	s, err := a.solicitudes.VerificarRUCManual(r.Context(), id, current.ID, plataformaapp.VerificacionManual{
		RazonSocial: input.RazonSocial, Estado: input.Estado, Condicion: input.Condicion,
		TipoContribuyente: input.TipoContribuyente, Actividad: input.Actividad, Nota: input.Nota,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	a.auditarPlataforma(r.Context(), current, "solicitud.ruc_verificado_manual", "solicitud", id, map[string]any{
		"ruc": s.RUC, "estado": s.RUCVerificacion.Estado, "condicion": s.RUCVerificacion.Condicion,
		"tipo_contribuyente": s.RUCVerificacion.TipoContribuyente,
	})
	writeJSON(w, http.StatusOK, s)
}

func rucsDemo() []map[string]string {
	out := make([]map[string]string, 0, len(consultaruc.RUCsDemo))
	for _, ruc := range []string{"20999900012", "20999900021", "10999900017", "10999900025", "20999900039", "20999900047", "20999900055"} {
		r := consultaruc.RUCsDemo[ruc]
		out = append(out, map[string]string{
			"ruc": ruc, "razon_social": r.RazonSocial, "estado": r.Estado, "condicion": r.Condicion,
			"tipo_contribuyente": r.TipoContribuyente,
		})
	}
	return out
}
