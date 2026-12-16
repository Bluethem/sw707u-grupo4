package sunat

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
)

type Mode string

const (
	ModeAccept Mode = "accept"
	ModeReject Mode = "reject"
	ModeError  Mode = "error"
)

type Fake struct {
	Mode Mode
}

func NewFake(mode Mode) *Fake {
	if mode == "" {
		mode = ModeFromEnv()
	}
	if mode == "" {
		mode = ModeAccept
	}
	return &Fake{Mode: mode}
}

func ModeFromEnv() Mode {
	return Mode(strings.ToLower(strings.TrimSpace(os.Getenv("SUNAT_FAKE_MODE"))))
}

func (f *Fake) Enviar(_ context.Context, comprobanteID string, _ []byte) (ports.SunatResult, error) {
	return f.applyMode(comprobanteID, "comprobante", func(id string) ports.SunatResult {
		return ports.SunatResult{
			Aceptado: true,
			Codigo:   "0",
			Mensaje:  "aceptado (fake SUNAT)",
			CDR:      []byte("CDR-OK:" + id),
		}
	})
}

// EnviarResumen simula sendSummary: en modo error falla el transporte; en los
// demás devuelve un ticket y el resultado se decide en ConsultarTicket.
func (f *Fake) EnviarResumen(_ context.Context, xmlFirmado []byte) (string, error) {
	if f.Mode == ModeError {
		return "", errors.New("error de transporte fake SUNAT")
	}
	if len(xmlFirmado) == 0 {
		return "", errors.New("fake SUNAT: resumen vacío")
	}
	return fmt.Sprintf("FAKE-%d", fakeTicketSeq.Add(1)), nil
}

func (f *Fake) ConsultarTicket(_ context.Context, ticket string) (ports.TicketResult, error) {
	switch f.Mode {
	case ModeError:
		return ports.TicketResult{}, errors.New("error de transporte fake SUNAT")
	case ModeReject:
		return ports.TicketResult{
			Estado:  ports.TicketRechazado,
			Codigo:  "FAKE-REJECT",
			Mensaje: "resumen rechazado (fake SUNAT)",
		}, nil
	default:
		return ports.TicketResult{
			Estado:  ports.TicketAceptado,
			Codigo:  "0",
			Mensaje: "resumen aceptado (fake SUNAT)",
			CDR:     []byte("CDR-TICKET:" + ticket),
		}, nil
	}
}

var fakeTicketSeq atomic.Int64

func (f *Fake) applyMode(
	id, kind string,
	onAccept func(id string) ports.SunatResult,
) (ports.SunatResult, error) {
	switch f.Mode {
	case ModeReject:
		return ports.SunatResult{
			Aceptado: false,
			Codigo:   "FAKE-REJECT",
			Mensaje:  fmt.Sprintf("%s rechazado (fake SUNAT)", kind),
		}, nil
	case ModeError:
		return ports.SunatResult{}, errors.New("error de transporte fake SUNAT")
	default:
		return onAccept(id), nil
	}
}
