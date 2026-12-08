package sunat_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
)

type limiterStub struct {
	espera time.Duration
	err    error
	calls  int
}

func (l *limiterStub) Tomar(_ context.Context, _ ports.SunatLimit) (time.Duration, error) {
	l.calls++
	return l.espera, l.err
}

func TestClient_Enviar_LimiterBlocked(t *testing.T) {
	limiter := &limiterStub{espera: 2 * time.Second}
	client := &sunat.Client{RUC: "20123456789", Limiter: limiter}

	_, err := client.Enviar(context.Background(), "comp-1", []byte(`<Invoice><cbc:ID>F001-1</cbc:ID></Invoice>`))
	if !errors.Is(err, ports.ErrGatewayOcupado) {
		t.Fatalf("err=%v want ErrGatewayOcupado", err)
	}
	if limiter.calls != 1 {
		t.Fatalf("limiter calls=%d want 1", limiter.calls)
	}
}

func TestClient_Enviar_LimiterError(t *testing.T) {
	sentinel := errors.New("redis caido")
	limiter := &limiterStub{err: sentinel}
	client := &sunat.Client{RUC: "20123456789", Limiter: limiter}

	_, err := client.Enviar(context.Background(), "comp-1", []byte(`<Invoice><cbc:ID>F001-1</cbc:ID></Invoice>`))
	if !errors.Is(err, sentinel) {
		t.Fatalf("err=%v want %v", err, sentinel)
	}
}
