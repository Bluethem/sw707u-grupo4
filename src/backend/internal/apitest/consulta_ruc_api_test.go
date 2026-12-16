package apitest

import (
	"context"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPI_ConsultaRUC_ProveedoresYAlta(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	platform := h.SeedPlatformAdmin(t)
	superToken, status := h.login(t, platform.Email, platform.Password)
	if status != http.StatusOK {
		t.Fatalf("login superadmin: %d", status)
	}

	// Un ApiPeruDev falso: tipo de contribuyente para dos RUC.
	falso := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token-secreto-abcd" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		b, _ := io.ReadAll(r.Body)
		switch {
		case strings.Contains(string(b), "10999900033"):
			_, _ = io.WriteString(w, `{"success":true,"code":"found","data":{"ruc":"10999900033","nombre_o_razon_social":"LOPEZ PRUEBA ANA","estado":"ACTIVO","condicion":"HABIDO","tipo_contribuyente":"PERSONA NATURAL SIN NEGOCIO"}}`)
		case strings.Contains(string(b), "20999900063"):
			_, _ = io.WriteString(w, `{"success":true,"code":"found","data":{"ruc":"20999900063","nombre_o_razon_social":"PRUEBA EXTERNA S.A.C.","estado":"ACTIVO","condicion":"HABIDO","tipo_contribuyente":"SOCIEDAD ANONIMA CERRADA","actividades_economicas":["COMERCIO"]}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"success":false,"code":"document_not_found","message":"El RUC no existe"}`)
		}
	}))
	defer falso.Close()
	h.consultaRUC.BaseURLs["apiperu"] = falso.URL

	// El superadmin y el administrador administran los proveedores; el cajero no.
	cajero := h.SeedUsuarioRol(t, seed.EmpresaID, gestiondomain.RolCajero)
	res := h.request(t, http.MethodGet, "/api/v1/plataforma/consulta-ruc", cajero, nil)
	requireStatus(t, res, http.StatusForbidden)
	res = h.request(t, http.MethodGet, "/api/v1/plataforma/consulta-ruc", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/consulta-ruc/proveedores/factiliza", seed.Token,
		map[string]any{"prioridad": 7})
	requireStatus(t, res, http.StatusOK)
	res = h.request(t, http.MethodGet, "/api/v1/plataforma/consulta-ruc", superToken, nil)
	requireStatus(t, res, http.StatusOK)
	var estado struct {
		Proveedores []struct {
			ID         string `json:"id"`
			Activo     bool   `json:"activo"`
			TieneToken bool   `json:"tiene_token"`
		} `json:"proveedores"`
		RUCsDemo []map[string]string `json:"rucs_demo"`
	}
	decodeResponse(t, res, &estado)
	if len(estado.Proveedores) != 4 || len(estado.RUCsDemo) != 7 {
		t.Fatalf("estado=%+v", estado)
	}

	// Cargar token y activar: la respuesta nunca devuelve el token.
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/consulta-ruc/proveedores/apiperu", superToken,
		map[string]any{"token": "token-secreto-abcd", "activo": true})
	requireStatus(t, res, http.StatusOK)
	cuerpo, _ := io.ReadAll(res.Body)
	if strings.Contains(string(cuerpo), "token-secreto") || !strings.Contains(string(cuerpo), `"token_final":"abcd"`) {
		t.Fatalf("respuesta=%s", cuerpo)
	}
	var enc []byte
	if err := h.pool.QueryRow(context.Background(), `SELECT token_enc FROM ruc_proveedores WHERE id='apiperu'`).Scan(&enc); err != nil ||
		strings.Contains(string(enc), "token-secreto") {
		t.Fatal("el token debe guardarse cifrado")
	}

	// Probar la consulta.
	res = h.request(t, http.MethodPost, "/api/v1/plataforma/consulta-ruc/probar", superToken,
		map[string]any{"ruc": "20999900063", "proveedor": "apiperu"})
	requireStatus(t, res, http.StatusOK)
	var prueba struct {
		Resultado struct {
			Fuente    string `json:"fuente"`
			Categoria string `json:"categoria"`
		} `json:"resultado"`
		Apta bool `json:"apta"`
	}
	decodeResponse(t, res, &prueba)
	if prueba.Resultado.Fuente != "apiperu" || prueba.Resultado.Categoria != "persona_juridica" || !prueba.Apta {
		t.Fatalf("prueba=%+v", prueba)
	}

	// Alta de una persona natural sin negocio: 422 con los datos para la ventana.
	res = h.request(t, http.MethodPost, "/api/v1/solicitudes-acceso", "", map[string]any{
		"ruc": "10999900033", "razon_social": "Ana Lopez", "admin_nombre": "Ana",
		"admin_email": "ana-sin-negocio@prueba.test", "acepta_privacidad": true,
	})
	requireStatus(t, res, http.StatusUnprocessableEntity)
	var sinNegocio struct {
		Codigo string `json:"codigo"`
		RUC    struct {
			Tipo string `json:"tipo_contribuyente"`
		} `json:"ruc"`
	}
	decodeResponse(t, res, &sinNegocio)
	if sinNegocio.Codigo != "ruc_sin_negocio" || sinNegocio.RUC.Tipo != "PERSONA NATURAL SIN NEGOCIO" {
		t.Fatalf("sin negocio=%+v", sinNegocio)
	}

	// Una empresa válida pasa y queda con los datos del proveedor.
	res = h.request(t, http.MethodPost, "/api/v1/solicitudes-acceso", "", map[string]any{
		"ruc": "20999900063", "razon_social": "Prueba Externa SAC", "admin_nombre": "Luis",
		"admin_email": "luis@prueba.test", "acepta_privacidad": true,
	})
	requireStatus(t, res, http.StatusCreated)
	var creada struct {
		ID string `json:"id"`
	}
	decodeResponse(t, res, &creada)

	// Verificación manual por el superadmin (tras revisar la Consulta RUC de SUNAT).
	res = h.request(t, http.MethodPost, "/api/v1/plataforma/solicitudes/"+creada.ID+"/verificacion-ruc", superToken,
		map[string]any{"estado": "activo", "condicion": "habido", "tipo_contribuyente": "Sociedad Anonima Cerrada",
			"actividad": "comercio", "nota": "Revisado en e-consultaruc"})
	requireStatus(t, res, http.StatusOK)
	var manual struct {
		RUCVerificacion struct {
			Fuente        string `json:"fuente"`
			Estado        string `json:"estado"`
			VerificadoPor string `json:"verificado_por"`
			Coincide      bool   `json:"coincide_razon_social"`
		} `json:"ruc_verificacion"`
	}
	decodeResponse(t, res, &manual)
	if manual.RUCVerificacion.Fuente != "manual" || manual.RUCVerificacion.Estado != "ACTIVO" ||
		manual.RUCVerificacion.VerificadoPor == "" || !manual.RUCVerificacion.Coincide {
		t.Fatalf("manual=%+v", manual)
	}

	// Contadores: una prueba y dos altas en apiperu hoy; con cupo 3 se agota.
	res = h.request(t, http.MethodGet, "/api/v1/plataforma/consulta-ruc", superToken, nil)
	requireStatus(t, res, http.StatusOK)
	var conUso struct {
		Proveedores []struct {
			ID  string `json:"id"`
			Hoy int    `json:"consultas_hoy"`
			Mes int    `json:"consultas_mes"`
		} `json:"proveedores"`
		Uso []struct {
			Proveedor string `json:"proveedor"`
			Origen    string `json:"origen"`
			Consultas int    `json:"consultas"`
		} `json:"uso"`
	}
	decodeResponse(t, res, &conUso)
	porOrigen := map[string]int{}
	for _, u := range conUso.Uso {
		if u.Proveedor == "apiperu" {
			porOrigen[u.Origen] += u.Consultas
		}
	}
	if porOrigen["prueba"] != 1 || porOrigen["alta"] != 2 {
		t.Fatalf("uso apiperu=%v (%+v)", porOrigen, conUso.Uso)
	}
	for _, p := range conUso.Proveedores {
		if p.ID == "apiperu" && (p.Hoy != 3 || p.Mes != 3) {
			t.Fatalf("contadores apiperu=%+v", p)
		}
	}
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/consulta-ruc/proveedores/apiperu", superToken,
		map[string]any{"cupo_mensual": 3})
	requireStatus(t, res, http.StatusOK)
	var conCupo struct {
		CupoAgotado bool `json:"cupo_agotado"`
	}
	decodeResponse(t, res, &conCupo)
	if !conCupo.CupoAgotado {
		t.Fatal("con 3 consultas y cupo 3 debe figurar agotado")
	}
	// Sin cupo, el alta salta apiperu; sin otro proveedor ni padrón queda sin verificar.
	res = h.request(t, http.MethodPost, "/api/v1/solicitudes-acceso", "", map[string]any{
		"ruc": "20999900071", "razon_social": "Otra Prueba SAC", "admin_nombre": "Luis",
		"admin_email": "luis2@prueba.test", "acepta_privacidad": true,
	})
	requireStatus(t, res, http.StatusCreated)
	var apiperuMes int
	if err := h.pool.QueryRow(context.Background(),
		`SELECT COALESCE(sum(consultas),0) FROM ruc_proveedor_uso WHERE proveedor = 'apiperu'`).Scan(&apiperuMes); err != nil || apiperuMes != 3 {
		t.Fatalf("con cupo agotado no debe consultarse apiperu: %d %v", apiperuMes, err)
	}

	// Límite diario: con 1 consulta de demo al día, la segunda prueba da 429.
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/consulta-ruc/proveedores/demo", superToken,
		map[string]any{"limite_diario": 1, "reportado_total": 300, "reportado_restante": 250})
	requireStatus(t, res, http.StatusOK)
	res = h.request(t, http.MethodPost, "/api/v1/plataforma/consulta-ruc/probar", superToken,
		map[string]any{"proveedor": "demo", "ruc": "20999900012"})
	requireStatus(t, res, http.StatusOK)
	res = h.request(t, http.MethodPost, "/api/v1/plataforma/consulta-ruc/probar", superToken,
		map[string]any{"proveedor": "demo", "ruc": "20999900012"})
	requireStatus(t, res, http.StatusTooManyRequests)
	res = h.request(t, http.MethodGet, "/api/v1/plataforma/consulta-ruc", superToken, nil)
	requireStatus(t, res, http.StatusOK)
	var conLimite struct {
		Proveedores []struct {
			ID        string `json:"id"`
			LimiteHoy bool   `json:"limite_diario_alcanzado"`
			Reportado *struct {
				Restante         int    `json:"restante"`
				RestanteEstimado int    `json:"restante_estimado"`
				Fuente           string `json:"fuente"`
			} `json:"cupo_reportado"`
		} `json:"proveedores"`
	}
	decodeResponse(t, res, &conLimite)
	for _, p := range conLimite.Proveedores {
		if p.ID != "demo" {
			continue
		}
		if !p.LimiteHoy || p.Reportado == nil || p.Reportado.Fuente != "manual" ||
			p.Reportado.Restante != 250 || p.Reportado.RestanteEstimado != 249 {
			t.Fatalf("demo=%+v reportado=%+v", p, p.Reportado)
		}
	}
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/consulta-ruc/proveedores/demo", superToken,
		map[string]any{"limite_diario": 0})
	requireStatus(t, res, http.StatusOK)

	// Con el demo activo, sus RUC ficticios responden sin token.
	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/consulta-ruc/proveedores/demo", superToken,
		map[string]any{"activo": true})
	requireStatus(t, res, http.StatusOK)
	res = h.request(t, http.MethodPost, "/api/v1/solicitudes-acceso", "", map[string]any{
		"ruc": "20999900039", "razon_social": "Empresa Demo Baja SAC", "admin_nombre": "X",
		"admin_email": "x@prueba.test", "acepta_privacidad": true,
	})
	requireStatus(t, res, http.StatusBadRequest)
}
