package app

import (
	"context"
	"testing"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
)

type firmaStub struct{ nombre string }

func (f *firmaStub) FirmarXML(context.Context, []byte) ([]byte, error) { return nil, nil }

type firmaResolverStub struct {
	empresaID string
	port      ports.FirmaPort
	err       error
}

func (r *firmaResolverStub) FirmaFor(_ context.Context, empresaID string) (ports.FirmaPort, error) {
	r.empresaID = empresaID
	return r.port, r.err
}

type gatewayStub struct{}

func (gatewayStub) Enviar(context.Context, string, []byte) (ports.SunatResult, error) {
	return ports.SunatResult{}, nil
}

func (gatewayStub) EnviarBaja(context.Context, string, string) (ports.SunatResult, error) {
	return ports.SunatResult{}, nil
}

func (gatewayStub) EnviarResumen(context.Context, string, []byte) (ports.SunatResult, error) {
	return ports.SunatResult{}, nil
}

type gatewayResolverStub struct {
	empresaID string
	gw        ports.SunatGateway
	err       error
}

func (r *gatewayResolverStub) GatewayFor(_ context.Context, empresaID string) (ports.SunatGateway, error) {
	r.empresaID = empresaID
	return r.gw, r.err
}

func TestEmisor_firma_UsesResolver(t *testing.T) {
	resolved := &firmaStub{nombre: "tenant"}
	resolver := &firmaResolverStub{port: resolved}
	e := &Emisor{Firma: &firmaStub{nombre: "global"}, FirmaFor: resolver}

	got, err := e.firma(context.Background(), "e1")
	if err != nil {
		t.Fatalf("firma: %v", err)
	}
	if resolver.empresaID != "e1" {
		t.Fatalf("resolver called with %q", resolver.empresaID)
	}
	if got != resolved {
		t.Fatal("expected tenant signer")
	}
}

func TestEmisor_firma_Fallback(t *testing.T) {
	global := &firmaStub{nombre: "global"}
	e := &Emisor{Firma: global}

	got, err := e.firma(context.Background(), "e1")
	if err != nil {
		t.Fatalf("firma: %v", err)
	}
	if got != global {
		t.Fatal("expected global signer")
	}
}

func TestDocumentos_firma_UsesResolver(t *testing.T) {
	resolved := &firmaStub{nombre: "tenant"}
	resolver := &firmaResolverStub{port: resolved}
	d := &Documentos{Firma: &firmaStub{nombre: "global"}, FirmaFor: resolver}

	got, err := d.firma(context.Background(), "e2")
	if err != nil {
		t.Fatalf("firma: %v", err)
	}
	if resolver.empresaID != "e2" {
		t.Fatalf("resolver called with %q", resolver.empresaID)
	}
	if got != resolved {
		t.Fatal("expected tenant signer")
	}
}

func TestProcesadorEnvio_gateway_UsesResolver(t *testing.T) {
	resolved := gatewayStub{}
	resolver := &gatewayResolverStub{gw: resolved}
	p := &ProcesadorEnvio{Sunat: gatewayStub{}, SunatFor: resolver}

	got, err := p.gateway(context.Background(), "e3")
	if err != nil {
		t.Fatalf("gateway: %v", err)
	}
	if resolver.empresaID != "e3" {
		t.Fatalf("resolver called with %q", resolver.empresaID)
	}
	if got != resolved {
		t.Fatal("expected tenant gateway")
	}
}

func TestProcesadorEnvio_gateway_Fallback(t *testing.T) {
	global := gatewayStub{}
	p := &ProcesadorEnvio{Sunat: global}

	got, err := p.gateway(context.Background(), "e3")
	if err != nil {
		t.Fatalf("gateway: %v", err)
	}
	if got != global {
		t.Fatal("expected global gateway")
	}
}

func TestProcesadorEnvio_gateway_ErrorWithoutConfig(t *testing.T) {
	p := &ProcesadorEnvio{}
	if _, err := p.gateway(context.Background(), "e3"); err == nil {
		t.Fatal("expected error without gateway")
	}
}
