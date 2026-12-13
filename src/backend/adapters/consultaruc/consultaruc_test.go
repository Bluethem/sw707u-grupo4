package consultaruc_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/consultaruc"
)

// servidor responde según la ruta pedida y verifica el token.
func servidor(t *testing.T, respuestas map[string]struct {
	status int
	body   string
}) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-123" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"clave inválida"}`)
			return
		}
		clave := r.Method + " " + r.URL.Path
		if r.Method == http.MethodPost {
			b, _ := io.ReadAll(r.Body)
			clave += " " + string(b)
		}
		resp, ok := respuestas[clave]
		if !ok {
			t.Errorf("petición inesperada: %s", clave)
			w.WriteHeader(http.StatusTeapot)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/ruc/") {
			w.Header().Set("X-Cupo-Mensual", "300")
			w.Header().Set("X-Cupo-Restante", "287")
		}
		w.WriteHeader(resp.status)
		_, _ = io.WriteString(w, resp.body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

type resp = struct {
	status int
	body   string
}

func TestFactiliza(t *testing.T) {
	srv := servidor(t, map[string]resp{
		"GET /v1/ruc/info/20552103816": {200, `{"status":200,"success":true,"message":"Exito","data":{"numero":"20552103816","nombre_o_razon_social":"AGROLIGHT PERU S.A.C.","tipo_contribuyente":"SOCIEDAD ANONIMA CERRADA","estado":"SUSPENSION TEMPORAL","condicion":"HABIDO","direccion":"PJ. JORGE BASADRE NRO. 158","direccion_completa":"PJ. JORGE BASADRE NRO. 158, LIMA - LIMA - SANTA ANITA"}}`},
		"GET /v1/ruc/info/20999999991": {404, `{"status":404,"success":false,"message":"No encontrado"}`},
	})
	c, _ := consultaruc.Nuevo(consultaruc.Factiliza, "tok-123", srv.URL, nil)
	r, err := c.Consultar(context.Background(), "20552103816")
	if err != nil || r.RazonSocial != "AGROLIGHT PERU S.A.C." || r.TipoContribuyente != "SOCIEDAD ANONIMA CERRADA" ||
		r.Estado != "SUSPENSION TEMPORAL" || !strings.HasSuffix(r.Direccion, "SANTA ANITA") {
		t.Fatalf("r=%+v err=%v", r, err)
	}
	if _, err := c.Consultar(context.Background(), "20999999991"); !errors.Is(err, consultaruc.ErrNoEncontrado) {
		t.Fatalf("no encontrado: %v", err)
	}
	malo, _ := consultaruc.Nuevo(consultaruc.Factiliza, "otro", srv.URL, nil)
	if _, err := malo.Consultar(context.Background(), "20552103816"); !errors.Is(err, consultaruc.ErrToken) {
		t.Fatalf("token: %v", err)
	}
}

func TestZodipe(t *testing.T) {
	srv := servidor(t, map[string]resp{
		"GET /api/v1/ruc/20330791412": {200, `{"ruc":"20330791412","razon_social":"ORYGEN PERU S.A.A.","estado":"ACTIVO","condicion":"HABIDO","direccion":"PASEO DEL BOSQUE NRO. 500","via_tipo":null,"actualizado":"2026-09-28"}`},
		"GET /api/v1/ruc/20999999991": {404, `{"error":"RUC no encontrado"}`},
		"GET /api/v1/ruc/20100070970": {429, `{"error":"cupo mensual agotado"}`},
	})
	c, _ := consultaruc.Nuevo(consultaruc.Zodipe, "tok-123", srv.URL, nil)
	r, err := c.Consultar(context.Background(), "20330791412")
	if err != nil || r.RazonSocial != "ORYGEN PERU S.A.A." || r.Estado != "ACTIVO" || r.TipoContribuyente != "" {
		t.Fatalf("r=%+v err=%v", r, err)
	}
	if cupo := c.(consultaruc.InformaCupo).UltimoCupo(); cupo == nil || cupo.Mensual != 300 || cupo.Restante != 287 {
		t.Fatalf("cupo=%+v", cupo)
	}
	if _, err := c.Consultar(context.Background(), "20999999991"); !errors.Is(err, consultaruc.ErrNoEncontrado) {
		t.Fatalf("no encontrado: %v", err)
	}
	if _, err := c.Consultar(context.Background(), "20100070970"); !errors.Is(err, consultaruc.ErrCuota) {
		t.Fatalf("cuota: %v", err)
	}
}

func TestApiPeru(t *testing.T) {
	srv := servidor(t, map[string]resp{
		`POST /ruc-sunat {"ruc":"20131312955"}`: {200, `{"success":true,"code":"found","retryable":false,"data":{"ruc":"20131312955","nombre_o_razon_social":"SUPERINTENDENCIA NACIONAL DE ADUANAS Y DE ADMINISTRACION TRIBUTARIA","estado":"ACTIVO","condicion":"HABIDO","direccion_completa":"AV. GARCILASO DE LA VEGA NRO. 1472 - LIMA - LIMA - LIMA","tipo_contribuyente":"INSTITUCION PUBLICA","fecha_inscripcion":"1993-05-24","actividades_economicas":["ACTIVIDADES DE LA ADMINISTRACION PUBLICA EN GENERAL"]},"time":0.9}`},
		`POST /ruc-sunat {"ruc":"20999999991"}`: {404, `{"success":false,"code":"document_not_found","retryable":false,"message":"El RUC no existe"}`},
		`POST /ruc-sunat {"ruc":"20100070970"}`: {503, `{"success":false,"code":"upstream_unavailable","retryable":true,"message":"El servicio de consulta no está disponible"}`},
	})
	c, _ := consultaruc.Nuevo(consultaruc.ApiPeru, "tok-123", srv.URL, nil)
	r, err := c.Consultar(context.Background(), "20131312955")
	if err != nil || r.TipoContribuyente != "INSTITUCION PUBLICA" || len(r.Actividades) != 1 || r.Condicion != "HABIDO" {
		t.Fatalf("r=%+v err=%v", r, err)
	}
	if _, err := c.Consultar(context.Background(), "20999999991"); !errors.Is(err, consultaruc.ErrNoEncontrado) {
		t.Fatalf("no encontrado: %v", err)
	}
	if _, err := c.Consultar(context.Background(), "20100070970"); !errors.Is(err, consultaruc.ErrNoDisponible) {
		t.Fatalf("no disponible: %v", err)
	}
}

func TestDemo(t *testing.T) {
	c, _ := consultaruc.Nuevo(consultaruc.Demo, "", "", nil)
	r, err := c.Consultar(context.Background(), "10999900025")
	if err != nil || r.TipoContribuyente != "PERSONA NATURAL SIN NEGOCIO" {
		t.Fatalf("r=%+v err=%v", r, err)
	}
	if _, err := c.Consultar(context.Background(), "20100070970"); !errors.Is(err, consultaruc.ErrNoAplica) {
		t.Fatalf("RUC real: %v", err)
	}
	// Todos los RUC demo tienen dígito verificador válido.
	f := []int{5, 4, 3, 2, 7, 6, 5, 4, 3, 2}
	for ruc := range consultaruc.RUCsDemo {
		s := 0
		for i := 0; i < 10; i++ {
			s += int(ruc[i]-'0') * f[i]
		}
		d := 11 - s%11
		if d == 10 {
			d = 0
		} else if d == 11 {
			d = 1
		}
		if int(ruc[10]-'0') != d {
			t.Fatalf("RUC demo %s con dígito verificador inválido", ruc)
		}
	}
}
