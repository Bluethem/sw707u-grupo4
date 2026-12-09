package apitest

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
)

func TestAPI_WebhookConfigurarYProbar(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	devToken := h.SeedUsuarioRol(t, seed.EmpresaID, gestiondomain.RolDesarrollador)

	res := h.request(t, http.MethodPost, "/api/v1/api-keys", devToken, map[string]any{
		"nombre": "webhook-test", "scopes": []string{"comprobantes:write"},
		"rate_limit_per_min": 60, "daily_request_limit": 1000,
	})
	requireStatus(t, res, http.StatusCreated)
	var key struct {
		ID string `json:"id"`
	}
	decodeResponse(t, res, &key)

	res = h.request(t, http.MethodPut, fmt.Sprintf("/api/v1/api-keys/%s/webhook", key.ID), devToken, map[string]any{
		"url": "https://example.com/flowfacture", "events": []string{"comprobante.aceptado"}, "activo": true,
	})
	requireStatus(t, res, http.StatusOK)
	var cfg struct {
		Secret string `json:"secret"`
	}
	decodeResponse(t, res, &cfg)
	if cfg.Secret == "" {
		t.Fatal("se esperaba secreto de webhook")
	}

	res = h.request(t, http.MethodGet, fmt.Sprintf("/api/v1/api-keys/%s/webhook", key.ID), devToken, nil)
	requireStatus(t, res, http.StatusOK)
	var leido struct {
		URL    string   `json:"url"`
		Events []string `json:"events"`
		Activo bool     `json:"activo"`
	}
	decodeResponse(t, res, &leido)
	if leido.URL != "https://example.com/flowfacture" || !leido.Activo || len(leido.Events) != 1 {
		t.Fatalf("config=%+v", leido)
	}

	res = h.request(t, http.MethodPost, fmt.Sprintf("/api/v1/api-keys/%s/webhook/probar", key.ID), devToken, nil)
	requireStatus(t, res, http.StatusAccepted)
	var prueba struct {
		EntregaID string `json:"entrega_id"`
	}
	decodeResponse(t, res, &prueba)
	if prueba.EntregaID == "" {
		t.Fatal("sin entrega_id")
	}

	var entregas int
	if err := h.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM webhook_entregas WHERE api_key_id = $1`, key.ID).Scan(&entregas); err != nil {
		t.Fatalf("contar entregas: %v", err)
	}
	if entregas == 0 {
		t.Fatal("no se encoló la entrega")
	}

	res = h.request(t, http.MethodGet, fmt.Sprintf("/api/v1/api-keys/%s/webhook/deliveries", key.ID), devToken, nil)
	requireStatus(t, res, http.StatusOK)

	// Revocar la key desactiva sus webhooks y cancela entregas pendientes.
	res = h.request(t, http.MethodDelete, fmt.Sprintf("/api/v1/api-keys/%s", key.ID), devToken, nil)
	requireStatus(t, res, http.StatusNoContent)

	res = h.request(t, http.MethodPut, fmt.Sprintf("/api/v1/api-keys/%s/webhook", key.ID), devToken, map[string]any{
		"url": "https://example.com/flowfacture", "events": []string{"comprobante.aceptado"}, "activo": true,
	})
	requireStatus(t, res, http.StatusConflict)

	res = h.request(t, http.MethodPost, fmt.Sprintf("/api/v1/api-keys/%s/webhook/probar", key.ID), devToken, nil)
	requireStatus(t, res, http.StatusConflict)

	var pendientes, fallidos int
	_ = h.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM webhook_entregas WHERE api_key_id = $1 AND estado = 'pending'`, key.ID).Scan(&pendientes)
	_ = h.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM webhook_entregas WHERE api_key_id = $1 AND estado = 'failed'`, key.ID).Scan(&fallidos)
	if pendientes != 0 || fallidos == 0 {
		t.Fatalf("entregas pendientes=%d fallidas=%d", pendientes, fallidos)
	}

	res = h.request(t, http.MethodGet, fmt.Sprintf("/api/v1/api-keys/%s/webhook", key.ID), seed.Token, nil)
	requireStatus(t, res, http.StatusForbidden)
}
