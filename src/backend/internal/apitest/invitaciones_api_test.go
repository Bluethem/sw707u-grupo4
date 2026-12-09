package apitest

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"testing"
	"time"
)

func TestAPI_InvitacionAceptar(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)

	email := fmt.Sprintf("invitado-%d@empresa.test", time.Now().UnixNano())
	res := h.request(t, http.MethodPost, "/api/v1/usuarios", seed.Token, map[string]any{
		"email": email, "password": "Temporal123!", "nombre": "Invitado", "rol": "cajero",
	})
	requireStatus(t, res, http.StatusCreated)

	var html string
	if err := h.pool.QueryRow(context.Background(),
		`SELECT html FROM email_outbox WHERE to_email = $1 ORDER BY creado_en DESC LIMIT 1`, email,
	).Scan(&html); err != nil {
		t.Fatalf("buscar email de invitacion: %v", err)
	}
	match := regexp.MustCompile(`/invitacion/([a-f0-9]+)`).FindStringSubmatch(html)
	if len(match) != 2 {
		t.Fatalf("url de invitacion no encontrada en html: %s", html)
	}
	token := match[1]

	res = h.request(t, http.MethodGet, "/api/v1/invitaciones/"+token, "", nil)
	requireStatus(t, res, http.StatusOK)
	var info struct {
		Email string `json:"email"`
		Rol   string `json:"rol"`
	}
	decodeResponse(t, res, &info)
	if info.Email != email || info.Rol != "cajero" {
		t.Fatalf("info=%+v", info)
	}

	res = h.request(t, http.MethodPost, "/api/v1/invitaciones/"+token, "", map[string]any{
		"password": "Nueva123!",
	})
	requireStatus(t, res, http.StatusOK)

	// El token es de un solo uso.
	res = h.request(t, http.MethodPost, "/api/v1/invitaciones/"+token, "", map[string]any{
		"password": "Otra12345!",
	})
	requireStatus(t, res, http.StatusBadRequest)

	if _, status := h.login(t, email, "Temporal123!"); status != http.StatusUnauthorized {
		t.Fatalf("password temporal status=%d want 401", status)
	}
	if token, status := h.login(t, email, "Nueva123!"); status != http.StatusOK {
		t.Fatalf("password nueva status=%d want 200", status)
	} else if token == "" {
		t.Fatal("login sin token")
	}
}
