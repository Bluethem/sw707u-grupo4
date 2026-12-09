package apitest

import (
	"net/http"
	"testing"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

// Regresión de seguridad: una API key sigue siendo una credencial de negocio,
// nunca un administrador. Aunque tenga todos los scopes, no entra a las rutas
// de sesión (usuarios, keys, series, empresa).
func TestAPIKey_NoAdministraLaEmpresa(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	key := h.SeedAPIKey(t, seed.EmpresaID, platformauth.ScopesNegocio(), 60, 1000)
	headers := map[string]string{"X-API-Key": key}

	casos := []struct {
		metodo string
		ruta   string
		body   any
	}{
		{http.MethodPost, "/api/v1/usuarios", map[string]any{
			"email": "intruso@empresa.test", "password": "Clave123!", "nombre": "Intruso", "rol": "administrador",
		}},
		{http.MethodGet, "/api/v1/api-keys", nil},
		{http.MethodPost, "/api/v1/series", map[string]any{"tipo": "boleta", "serie": "B002", "siguiente": 1}},
		{http.MethodGet, "/api/v1/empresas/me", nil},
		{http.MethodGet, "/api/v1/auditoria", nil},
	}
	for _, caso := range casos {
		res := h.requestWithHeaders(t, caso.metodo, caso.ruta, "", caso.body, headers)
		requireStatus(t, res, http.StatusUnauthorized)
	}
}

func TestAPIKey_ScopesPorRuta(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)

	lectura := h.SeedAPIKey(t, seed.EmpresaID, []string{platformauth.ScopeCatalogoRead}, 60, 1000)
	res := h.requestWithHeaders(t, http.MethodGet, "/api/v1/productos", "", nil,
		map[string]string{"X-API-Key": lectura})
	requireStatus(t, res, http.StatusOK)

	// GET /series no exige scope: una key que emite necesita conocer las series.
	res = h.requestWithHeaders(t, http.MethodGet, "/api/v1/series", "", nil,
		map[string]string{"X-API-Key": lectura})
	requireStatus(t, res, http.StatusOK)

	soloEscritura := h.SeedAPIKey(t, seed.EmpresaID, []string{platformauth.ScopeComprobantesWrite}, 60, 1000)
	for _, ruta := range []string{"/api/v1/productos", "/api/v1/clientes"} {
		res := h.requestWithHeaders(t, http.MethodGet, ruta, "", nil,
			map[string]string{"X-API-Key": soloEscritura})
		requireStatus(t, res, http.StatusForbidden)
	}
}

func TestAPIKey_EmiteYReportaConsumo(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmisionReady(t)
	key := h.SeedAPIKey(t, seed.EmpresaID,
		[]string{platformauth.ScopeComprobantesWrite, platformauth.ScopeComprobantesRead}, 60, 1000)

	res := h.requestWithHeaders(t, http.MethodPost, "/api/v1/comprobantes", "", map[string]any{
		"tipo":  "boleta",
		"serie": "B001",
		"cliente": map[string]any{
			"tipo_doc": "DNI", "numero": "12345678", "razon_social": "Juan Perez",
		},
		"lineas": []map[string]any{{
			"producto_id": "p1", "cantidad": 1,
			"precio_unitario": "118.00", "afectacion": "gravado",
		}},
	}, map[string]string{
		"X-API-Key":       key,
		"Idempotency-Key": "api-key-emision-1",
	})
	requireStatus(t, res, http.StatusCreated)

	devToken := h.SeedUsuarioRol(t, seed.EmpresaID, gestiondomain.RolDesarrollador)
	res = h.request(t, http.MethodGet, "/api/v1/developers/usage", devToken, nil)
	requireStatus(t, res, http.StatusOK)
	var consumo struct {
		Keys []struct {
			Uso struct {
				Requests int64 `json:"requests"`
				S2xx     int64 `json:"2xx"`
			} `json:"uso"`
		} `json:"keys"`
		Empresa struct {
			Comprobantes int64 `json:"comprobantes_emitidos"`
			Envios       int64 `json:"envios_sunat"`
		} `json:"empresa"`
	}
	decodeResponse(t, res, &consumo)
	if len(consumo.Keys) != 1 || consumo.Keys[0].Uso.Requests < 1 || consumo.Keys[0].Uso.S2xx < 1 {
		t.Fatalf("consumo=%+v", consumo)
	}
	if consumo.Empresa.Comprobantes < 1 {
		t.Fatalf("comprobantes del dia=%d", consumo.Empresa.Comprobantes)
	}

	// El administrador no entra al portal de desarrolladores.
	res = h.request(t, http.MethodGet, "/api/v1/developers/usage", seed.Token, nil)
	requireStatus(t, res, http.StatusForbidden)
}

func TestAPIKey_CuotaDiaria(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	key := h.SeedAPIKey(t, seed.EmpresaID, []string{platformauth.ScopeCatalogoRead}, 60, 1)
	headers := map[string]string{"X-API-Key": key}

	res := h.requestWithHeaders(t, http.MethodGet, "/api/v1/productos", "", nil, headers)
	requireStatus(t, res, http.StatusOK)

	res = h.requestWithHeaders(t, http.MethodGet, "/api/v1/productos", "", nil, headers)
	requireStatus(t, res, http.StatusTooManyRequests)
	if res.Header.Get("Retry-After") == "" {
		t.Fatal("429 sin Retry-After")
	}
}

func TestAPIKey_RateLimitPorMinuto(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	key := h.SeedAPIKey(t, seed.EmpresaID, []string{platformauth.ScopeCatalogoRead}, 1, 1000)
	headers := map[string]string{"X-API-Key": key}

	res := h.requestWithHeaders(t, http.MethodGet, "/api/v1/productos", "", nil, headers)
	requireStatus(t, res, http.StatusOK)

	res = h.requestWithHeaders(t, http.MethodGet, "/api/v1/productos", "", nil, headers)
	requireStatus(t, res, http.StatusTooManyRequests)
}

func TestAPIKey_LineaLibre(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmisionReady(t)
	key := h.SeedAPIKey(t, seed.EmpresaID,
		[]string{platformauth.ScopeComprobantesWrite, platformauth.ScopeComprobantesRead}, 60, 1000)

	body := map[string]any{
		"tipo":  "boleta",
		"serie": "B001",
		"cliente": map[string]any{
			"tipo_doc": "DNI", "numero": "12345678", "razon_social": "Juan Perez",
		},
		"lineas": []map[string]any{{
			"descripcion": "Curso online", "unidad": "NIU", "cantidad": 1,
			"precio_unitario": "118.00", "afectacion": "gravado",
		}},
	}
	headers := map[string]string{"X-API-Key": key, "Idempotency-Key": "libre-1"}

	res := h.requestWithHeaders(t, http.MethodPost, "/api/v1/comprobantes/libre", "", body, headers)
	requireStatus(t, res, http.StatusCreated)
	var creado struct {
		ID     string `json:"id"`
		Total  string `json:"total"`
		Lineas []struct {
			ProductoID  string `json:"producto_id"`
			Descripcion string `json:"descripcion"`
		} `json:"lineas"`
	}
	decodeResponse(t, res, &creado)
	if len(creado.Lineas) != 1 || creado.Lineas[0].ProductoID != "" || creado.Lineas[0].Descripcion != "Curso online" {
		t.Fatalf("lineas=%+v", creado.Lineas)
	}

	// Reintento con la misma Idempotency-Key: no duplica.
	res = h.requestWithHeaders(t, http.MethodPost, "/api/v1/comprobantes/libre", "", body, headers)
	requireStatus(t, res, http.StatusOK)
	var repetido struct {
		ID string `json:"id"`
	}
	decodeResponse(t, res, &repetido)
	if repetido.ID != creado.ID {
		t.Fatalf("id=%q want %q", repetido.ID, creado.ID)
	}

	// La sesión humana no puede usar el endpoint de líneas libres.
	res = h.request(t, http.MethodPost, "/api/v1/comprobantes/libre", seed.Token, body)
	requireStatus(t, res, http.StatusUnauthorized)
}
