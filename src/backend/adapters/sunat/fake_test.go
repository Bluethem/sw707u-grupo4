package sunat_test

import (
	"context"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"testing"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat"
)

func TestFakeSUNAT_Accept(t *testing.T) {
	res, err := sunat.NewFake(sunat.ModeAccept).Enviar(context.Background(), "c-1", []byte("<xml/>"))
	if err != nil {
		t.Fatalf("Enviar: %v", err)
	}
	if !res.Aceptado {
		t.Fatal("Aceptado = false; want true")
	}
	if string(res.CDR) != "CDR-OK:c-1" {
		t.Fatalf("CDR = %q", res.CDR)
	}
}

func TestFakeSUNAT_Reject(t *testing.T) {
	res, err := sunat.NewFake(sunat.ModeReject).Enviar(context.Background(), "c-1", nil)
	if err != nil {
		t.Fatalf("Enviar: %v", err)
	}
	if res.Aceptado {
		t.Fatal("Aceptado = true; want false")
	}
}

func TestFakeSUNAT_Error(t *testing.T) {
	_, err := sunat.NewFake(sunat.ModeError).Enviar(context.Background(), "c-1", nil)
	if err == nil {
		t.Fatal("expected transport error")
	}
}

func TestFakeSUNAT_TicketAccept(t *testing.T) {
	f := sunat.NewFake(sunat.ModeAccept)
	ticket, err := f.EnviarResumen(context.Background(), []byte("<SummaryDocuments/>"))
	if err != nil || ticket == "" {
		t.Fatalf("EnviarResumen: ticket=%q err=%v", ticket, err)
	}
	res, err := f.ConsultarTicket(context.Background(), ticket)
	if err != nil || res.Estado != ports.TicketAceptado || string(res.CDR) != "CDR-TICKET:"+ticket {
		t.Fatalf("ConsultarTicket: %+v err=%v", res, err)
	}
}

func TestFakeSUNAT_TicketReject(t *testing.T) {
	f := sunat.NewFake(sunat.ModeReject)
	ticket, err := f.EnviarResumen(context.Background(), []byte("<VoidedDocuments/>"))
	if err != nil {
		t.Fatalf("EnviarResumen: %v", err)
	}
	res, err := f.ConsultarTicket(context.Background(), ticket)
	if err != nil || res.Estado != ports.TicketRechazado {
		t.Fatalf("ConsultarTicket reject: %+v err=%v", res, err)
	}
}

func TestFakeSUNAT_ResumenError(t *testing.T) {
	_, err := sunat.NewFake(sunat.ModeError).EnviarResumen(context.Background(), []byte("<x/>"))
	if err == nil {
		t.Fatal("expected transport error on resumen")
	}
}
