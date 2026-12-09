package resend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
)

func TestClient_Enviar(t *testing.T) {
	var recibido map[string]any
	var auth, idem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		idem = r.Header.Get("Idempotency-Key")
		_ = json.NewDecoder(r.Body).Decode(&recibido)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"email-1"}`))
	}))
	defer srv.Close()

	client := NewClientWithEndpoint("key-1", "FlowFacture <no-reply@flowfacture.test>", "reply@flowfacture.test", srv.URL)
	err := client.Enviar(context.Background(), notificaciones.Mensaje{
		To: "user@test.local", Subject: "Hola", HTML: "<p>hola</p>", Text: "hola",
		IdempotencyKey: "invitacion/1",
	})
	if err != nil {
		t.Fatalf("Enviar: %v", err)
	}
	if auth != "Bearer key-1" || idem != "invitacion/1" {
		t.Fatalf("headers auth=%q idem=%q", auth, idem)
	}
	if recibido["from"] != "FlowFacture <no-reply@flowfacture.test>" || recibido["subject"] != "Hola" {
		t.Fatalf("payload=%+v", recibido)
	}
	to, _ := recibido["to"].([]any)
	if len(to) != 1 || to[0] != "user@test.local" {
		t.Fatalf("to=%+v", recibido["to"])
	}
}

func TestClient_EnviarError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"dominio no verificado","name":"validation_error"}`))
	}))
	defer srv.Close()

	client := NewClientWithEndpoint("key-1", "a@b.test", "", srv.URL)
	err := client.Enviar(context.Background(), notificaciones.Mensaje{To: "user@test.local", Subject: "x"})
	if err == nil || !strings.Contains(err.Error(), "dominio no verificado") {
		t.Fatalf("error=%v", err)
	}
}
