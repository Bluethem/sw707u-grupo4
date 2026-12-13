package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/consultaruc"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	gestionapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/app"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

// GET /api/v1/clientes/consulta-documento?tipo_doc=DNI|RUC&numero=...
// Si el cliente ya está registrado en la empresa, lo devuelve sin consultar.
func (a *API) consultarDocumentoCliente(w http.ResponseWriter, r *http.Request) {
	tipo := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("tipo_doc")))
	numero := strings.TrimSpace(r.URL.Query().Get("numero"))
	// La misma validación de formato que al guardar el cliente.
	if err := gestiondomain.ValidarCliente(gestiondomain.Cliente{TipoDoc: tipo, Numero: numero, RazonSocial: "-", Direccion: "-"}); err != nil {
		writeDomainError(w, err)
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())

	existentes, _, err := a.gestion.ListarClientes(r.Context(), current.EmpresaID, gestionapp.ListarClientesFilter{Q: numero, Limit: 20})
	if err == nil {
		for _, c := range existentes {
			if c.TipoDoc == tipo && c.Numero == numero {
				writeJSON(w, http.StatusOK, map[string]any{
					"tipo_doc": tipo, "numero": numero, "encontrado": true, "fuente": "clientes",
					"nombre": c.RazonSocial, "direccion": c.Direccion, "apto_factura": tipo == gestiondomain.TipoDocRUC,
					"cliente": clienteResponse(c),
					"aviso":   "Ya está registrado como cliente.",
				})
				return
			}
		}
	}

	if a.consultaRUC == nil {
		writeError(w, http.StatusServiceUnavailable, "la consulta de documentos no está configurada")
		return
	}
	var res postgres.DocumentoCliente
	if tipo == gestiondomain.TipoDocRUC {
		res, err = a.consultaRUC.ConsultarRUCCliente(r.Context(), numero)
	} else {
		res, err = a.consultaRUC.ConsultarDNI(r.Context(), numero)
	}
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, res)
	case errors.Is(err, postgres.ErrSinFuenteDNI):
		writeError(w, http.StatusServiceUnavailable,
			"no hay una API de DNI activa (Factiliza o ApiPeruDev): escribe el nombre a mano")
	case errors.Is(err, plataformadomain.ErrPadronNoDisponible):
		writeError(w, http.StatusServiceUnavailable,
			"no hay padrón ni API de RUC disponible: escribe la razón social a mano")
	case errors.Is(err, consultaruc.ErrLimiteLocal), errors.Is(err, consultaruc.ErrCuota):
		writeError(w, http.StatusServiceUnavailable,
			"se alcanzó el límite de consultas de hoy: escribe los datos a mano")
	default:
		writeError(w, http.StatusServiceUnavailable,
			"no se pudo consultar el documento ahora: escribe los datos a mano")
	}
}
