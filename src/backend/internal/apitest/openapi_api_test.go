package apitest

import (
	"net/http"
	"testing"
)

func TestAPI_OpenAPI(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)

	res := h.request(t, http.MethodGet, "/api/openapi.json", "", nil)
	requireStatus(t, res, http.StatusUnauthorized)

	res = h.request(t, http.MethodGet, "/api/openapi.json", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var spec struct {
		OpenAPI string         `json:"openapi"`
		Paths   map[string]any `json:"paths"`
	}
	decodeResponse(t, res, &spec)
	if spec.OpenAPI == "" || len(spec.Paths) == 0 {
		t.Fatalf("openapi invalido")
	}
}
