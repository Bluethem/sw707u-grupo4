package apitest

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestAPI_SolicitudDesarrollador(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	email := fmt.Sprintf("dev-solicitud-%d@empresa.test", time.Now().UnixNano())

	res := h.request(t, http.MethodPost, "/api/v1/solicitudes-desarrollador", "", map[string]any{
		"ruc": "20100070970", "nombre": "Dev Solicitante", "email": email,
	})
	requireStatus(t, res, http.StatusCreated)
	var creada struct {
		ID     string `json:"id"`
		Estado string `json:"estado"`
	}
	decodeResponse(t, res, &creada)
	if creada.ID == "" || creada.Estado != "pendiente" {
		t.Fatalf("solicitud=%+v", creada)
	}

	// El admin del tenant la lista.
	res = h.request(t, http.MethodGet, "/api/v1/solicitudes-desarrollador?estado=pendiente", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var lista []struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	decodeResponse(t, res, &lista)
	if len(lista) != 1 || lista[0].Email != email {
		t.Fatalf("lista=%+v", lista)
	}

	// Aprobación: crea usuario + contraseña temporal + invitación.
	res = h.request(t, http.MethodPost,
		fmt.Sprintf("/api/v1/solicitudes-desarrollador/%s/aprobar", creada.ID), seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var aprobada struct {
		Password string `json:"password_temporal"`
		Usuario  struct {
			Email string `json:"email"`
			Rol   string `json:"rol"`
		} `json:"usuario"`
	}
	decodeResponse(t, res, &aprobada)
	if aprobada.Password == "" || aprobada.Usuario.Email != email || aprobada.Usuario.Rol != "desarrollador" {
		t.Fatalf("aprobada=%+v", aprobada)
	}

	// La invitación quedó en el outbox y el usuario puede entrar.
	var outbox int
	if err := h.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM email_outbox WHERE to_email = $1`, email).Scan(&outbox); err != nil {
		t.Fatalf("contar outbox: %v", err)
	}
	if outbox == 0 {
		t.Fatal("no se encoló la invitación")
	}
	if token, status := h.login(t, email, aprobada.Password); status != http.StatusOK || token == "" {
		t.Fatalf("login desarrollador status=%d", status)
	}

	// Rechazo de otra solicitud.
	email2 := fmt.Sprintf("dev-rechazo-%d@empresa.test", time.Now().UnixNano())
	res = h.request(t, http.MethodPost, "/api/v1/solicitudes-desarrollador", "", map[string]any{
		"ruc": "20100070970", "nombre": "Dev Rechazo", "email": email2,
	})
	requireStatus(t, res, http.StatusCreated)
	var creada2 struct {
		ID string `json:"id"`
	}
	decodeResponse(t, res, &creada2)
	res = h.request(t, http.MethodPost,
		fmt.Sprintf("/api/v1/solicitudes-desarrollador/%s/rechazar", creada2.ID), seed.Token,
		map[string]any{"motivo": "no pertenece al equipo"})
	requireStatus(t, res, http.StatusOK)
}
