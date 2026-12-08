package httpapi

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	factapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/app"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
)

type credsRepoHTTPFake struct {
	creds     *ports.SunatCredenciales
	guardado  *ports.SunatCredenciales
	eliminado bool
}

func (f *credsRepoHTTPFake) Obtener(context.Context, string) (*ports.SunatCredenciales, error) {
	return f.creds, nil
}

func (f *credsRepoHTTPFake) Guardar(_ context.Context, c ports.SunatCredenciales) error {
	f.guardado = &c
	f.creds = &c
	return nil
}

func (f *credsRepoHTTPFake) Eliminar(context.Context, string) error {
	f.eliminado = true
	return nil
}

func TestObtenerCredencialesSunat_NotConfigured(t *testing.T) {
	api := &API{credenciales: &factapp.CredencialesSunat{Repo: &credsRepoHTTPFake{}}}
	req := reqWithUser(httptest.NewRequest(http.MethodGet, "/api/v1/empresas/me/sunat", nil), "emp-1")
	rec := httptest.NewRecorder()

	api.obtenerCredencialesSunat(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"configurado":false`) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestGuardarCredencialesSunat(t *testing.T) {
	repo := &credsRepoHTTPFake{}
	api := &API{credenciales: &factapp.CredencialesSunat{Repo: repo}}
	cert := base64.StdEncoding.EncodeToString([]byte("pfx"))
	body := `{"ruc":"20100070970","sol_user":"MODDATOS","sol_password":"clave",` +
		`"cert_pfx_base64":"` + cert + `","cert_password":"cp","env":"beta",` +
		`"min_interval_seconds":30,"max_envios_dia":200}`
	req := reqWithUser(httptest.NewRequest(http.MethodPut, "/api/v1/empresas/me/sunat", strings.NewReader(body)), "emp-1")
	rec := httptest.NewRecorder()

	api.guardarCredencialesSunat(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s want 200", rec.Code, rec.Body.String())
	}
	if repo.guardado == nil {
		t.Fatal("no se guardaron credenciales")
	}
	if repo.guardado.RUC != "20100070970" || string(repo.guardado.CertPFX) != "pfx" {
		t.Fatalf("guardado=%+v", repo.guardado)
	}
	if !strings.Contains(rec.Body.String(), `"configurado":true`) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestGuardarCredencialesSunat_InvalidBase64(t *testing.T) {
	api := &API{credenciales: &factapp.CredencialesSunat{Repo: &credsRepoHTTPFake{}}}
	body := `{"ruc":"20100070970","sol_user":"U","sol_password":"P",` +
		`"cert_pfx_base64":"%%%","cert_password":"cp","env":"beta",` +
		`"min_interval_seconds":30,"max_envios_dia":200}`
	req := reqWithUser(httptest.NewRequest(http.MethodPut, "/api/v1/empresas/me/sunat", strings.NewReader(body)), "emp-1")
	rec := httptest.NewRecorder()

	api.guardarCredencialesSunat(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s want 400", rec.Code, rec.Body.String())
	}
}

func TestEliminarCredencialesSunat(t *testing.T) {
	repo := &credsRepoHTTPFake{}
	api := &API{credenciales: &factapp.CredencialesSunat{Repo: repo}}
	req := reqWithUser(httptest.NewRequest(http.MethodDelete, "/api/v1/empresas/me/sunat", nil), "emp-1")
	rec := httptest.NewRecorder()

	api.eliminarCredencialesSunat(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d want 204", rec.Code)
	}
	if !repo.eliminado {
		t.Fatal("no se eliminaron credenciales")
	}
}

func TestObtenerCredencialesSunat_NilService(t *testing.T) {
	api := &API{}
	req := reqWithUser(httptest.NewRequest(http.MethodGet, "/api/v1/empresas/me/sunat", nil), "emp-1")
	rec := httptest.NewRecorder()
	api.obtenerCredencialesSunat(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d want 500", rec.Code)
	}
}

func TestGuardarCredencialesSunat_NilService(t *testing.T) {
	api := &API{}
	req := reqWithUser(httptest.NewRequest(http.MethodPut, "/api/v1/empresas/me/sunat", strings.NewReader(`{}`)), "emp-1")
	rec := httptest.NewRecorder()
	api.guardarCredencialesSunat(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d want 500", rec.Code)
	}
}

func TestGuardarCredencialesSunat_ValidationError(t *testing.T) {
	api := &API{credenciales: &factapp.CredencialesSunat{
		Repo: &credsRepoHTTPFake{}, AllowProduction: false,
	}}
	cert := base64.StdEncoding.EncodeToString([]byte("pfx"))
	body := `{"ruc":"20100070970","sol_user":"U","sol_password":"P",` +
		`"cert_pfx_base64":"` + cert + `","cert_password":"cp","env":"production",` +
		`"min_interval_seconds":30,"max_envios_dia":200}`
	req := reqWithUser(httptest.NewRequest(http.MethodPut, "/api/v1/empresas/me/sunat", strings.NewReader(body)), "emp-1")
	rec := httptest.NewRecorder()
	api.guardarCredencialesSunat(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s want 400", rec.Code, rec.Body.String())
	}
}

func TestEliminarCredencialesSunat_NilService(t *testing.T) {
	api := &API{}
	req := reqWithUser(httptest.NewRequest(http.MethodDelete, "/api/v1/empresas/me/sunat", nil), "emp-1")
	rec := httptest.NewRecorder()
	api.eliminarCredencialesSunat(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d want 500", rec.Code)
	}
}
