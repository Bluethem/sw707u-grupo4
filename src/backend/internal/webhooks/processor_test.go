package webhooks_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/webhooks"
)

type repoFake struct {
	entregas []webhooks.Entrega
	done     []string
	retry    []string
	failed   []string
}

func (f *repoFake) Destinos(context.Context, string, string) ([]webhooks.Destino, error) {
	return nil, nil
}
func (f *repoFake) Enqueue(context.Context, webhooks.Entrega) error { return nil }
func (f *repoFake) Claim(context.Context, int) ([]webhooks.Entrega, error) {
	return f.entregas, nil
}
func (f *repoFake) MarkDone(_ context.Context, id string, _ int) error {
	f.done = append(f.done, id)
	return nil
}
func (f *repoFake) MarkRetry(_ context.Context, id string, _ int, _ string, _ time.Time) error {
	f.retry = append(f.retry, id)
	return nil
}
func (f *repoFake) MarkFailed(_ context.Context, id string, _ int, _ string) error {
	f.failed = append(f.failed, id)
	return nil
}
func (f *repoFake) ListarEntregas(context.Context, string, string, int) ([]webhooks.EntregaResumen, error) {
	return nil, nil
}
func (f *repoFake) Configurar(context.Context, string, string, string, []string, bool, string) (string, error) {
	return "", nil
}
func (f *repoFake) ObtenerConfig(context.Context, string, string) (*webhooks.Config, error) {
	return nil, nil
}
func (f *repoFake) ObtenerSecreto(context.Context, string, string) (string, error) { return "", nil }
func (f *repoFake) EliminarConfig(context.Context, string, string) error           { return nil }

func TestProcessor_FirmaYExito(t *testing.T) {
	const secret = "whsec_test"
	now := time.Unix(1700000000, 0)
	payload := []byte(`{"evento":"comprobante.aceptado"}`)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(fmt.Sprintf("%d.%s", now.Unix(), payload)))
	esperada := fmt.Sprintf("t=%d,v1=%s", now.Unix(), hex.EncodeToString(mac.Sum(nil)))

	var firma, evento, delivery string
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		firma = r.Header.Get("X-FlowFacture-Signature")
		evento = r.Header.Get("X-FlowFacture-Event")
		delivery = r.Header.Get("X-FlowFacture-Delivery")
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	repo := &repoFake{entregas: []webhooks.Entrega{{
		ID: "e1", URL: srv.URL, Secret: secret, Evento: webhooks.EventoAceptado,
		Payload: payload, Intentos: 1,
	}}}
	p := &webhooks.Processor{Repo: repo, Now: func() time.Time { return now }}
	if err := p.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if len(repo.done) != 1 || repo.done[0] != "e1" {
		t.Fatalf("done=%v", repo.done)
	}
	if evento != webhooks.EventoAceptado || delivery != "e1" {
		t.Fatalf("evento=%q delivery=%q", evento, delivery)
	}
	if firma != esperada {
		t.Fatalf("firma=%q want %q", firma, esperada)
	}
	if string(body) != string(payload) {
		t.Fatalf("body=%s", body)
	}
}

func TestProcessor_ReintentaError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	repo := &repoFake{entregas: []webhooks.Entrega{{
		ID: "e1", URL: srv.URL, Secret: "s", Payload: []byte(`{}`), Intentos: 1,
	}}}
	p := &webhooks.Processor{Repo: repo, MaxIntentos: 5}
	if err := p.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if len(repo.retry) != 1 {
		t.Fatalf("retry=%v failed=%v", repo.retry, repo.failed)
	}
}

func TestValidarURL(t *testing.T) {
	if err := webhooks.ValidarURL("https://example.com/webhook"); err != nil {
		t.Fatalf("url valida: %v", err)
	}
	for _, raw := range []string{"http://localhost:3000/hook", "http://127.0.0.1/x", "ftp://example.com"} {
		if err := webhooks.ValidarURL(raw); err == nil {
			t.Fatalf("%q deberia fallar", raw)
		}
	}
}
