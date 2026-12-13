package sunat_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/firma"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat/simulador"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/ubl"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/config"
	"github.com/shopspring/decimal"
)

// TestBeta_SUNATReal recorre el flujo completo contra el servidor de pruebas
// real de SUNAT (e-beta): factura y boleta por sendBill, resumen diario y
// comunicación de baja por sendSummary + getStatus. Usa el usuario público de
// pruebas MODDATOS y un certificado autofirmado generado al vuelo.
//
//	SUNAT_BETA=1 go test ./adapters/sunat/ -run TestBeta -v -count=1
//
// SUNAT_BETA_RUC cambia el RUC emisor (por defecto el de la empresa demo).
func TestBeta_SUNATReal(t *testing.T) {
	if os.Getenv("SUNAT_BETA") != "1" {
		t.Skip("prueba contra SUNAT beta real: defina SUNAT_BETA=1")
	}
	ruc := os.Getenv("SUNAT_BETA_RUC")
	if ruc == "" {
		ruc = "20100070970"
	}
	const razon = "FLOWFACTURE PRUEBAS SAC"
	ctx := context.Background()

	pfx, err := simulador.GenerarCertificadoPrueba("FlowFacture beta", "beta1234", 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	firmador, err := firma.NewPKCS12FromBytes(pfx, "beta1234")
	if err != nil {
		t.Fatal(err)
	}
	client := &sunat.Client{
		Endpoint: config.DefaultSunatBetaURL, RUC: ruc,
		SOLUser: "MODDATOS", SOLPassword: "moddatos", Mode: "beta",
	}
	// e-beta responde 401 si los envíos llegan muy seguidos.
	pausa := func() { time.Sleep(15 * time.Second) }
	ahora := time.Now()
	// Números distintos en cada corrida: SUNAT rechaza reenvíos (código 1033).
	base := ahora.Unix() % 90_000_000

	firmar := func(xml []byte, err error) []byte {
		t.Helper()
		if err != nil {
			t.Fatalf("generar XML: %v", err)
		}
		out, err := firmador.FirmarXML(ctx, xml)
		if err != nil {
			t.Fatalf("firmar: %v", err)
		}
		return out
	}
	esperarTicket := func(ticket string) ports.TicketResult {
		t.Helper()
		for i := 0; i < 12; i++ {
			pausa()
			res, err := client.ConsultarTicket(ctx, ticket)
			if err != nil {
				// El worker reintenta estos errores; aquí igual.
				t.Logf("getStatus %s (intento %d): %v", ticket, i+1, err)
				continue
			}
			if res.Estado != ports.TicketEnProceso {
				return res
			}
		}
		t.Fatalf("ticket %s sigue en proceso", ticket)
		return ports.TicketResult{}
	}

	factura := comprobanteBeta(domain.TipoFactura, "F001", base, ahora)
	factura.Cliente = &domain.DatosCliente{TipoDoc: "RUC", Numero: "20601234561", RazonSocial: "CLIENTE DE PRUEBA SAC"}
	res, err := client.Enviar(ctx, "factura", firmar(ubl.Generar(factura, ruc, razon)))
	if err != nil {
		t.Fatalf("sendBill factura: %v", err)
	}
	t.Logf("factura %s-%d: aceptado=%v %s %s", factura.Serie, factura.Numero, res.Aceptado, res.Codigo, res.Mensaje)
	if !res.Aceptado {
		t.Fatalf("SUNAT rechazó la factura: %s %s", res.Codigo, res.Mensaje)
	}

	pausa()
	boleta := comprobanteBeta(domain.TipoBoleta, "B001", base, ahora)
	res, err = client.Enviar(ctx, "boleta", firmar(ubl.Generar(boleta, ruc, razon)))
	if err != nil {
		t.Fatalf("sendBill boleta: %v", err)
	}
	t.Logf("boleta %s-%d: aceptado=%v %s %s", boleta.Serie, boleta.Numero, res.Aceptado, res.Codigo, res.Mensaje)
	if !res.Aceptado {
		t.Fatalf("SUNAT rechazó la boleta: %s %s", res.Codigo, res.Mensaje)
	}

	hoy := ubl.FechaPeru(ahora)
	corr := int(base%9000) + 1

	pausa()
	// Resumen diario: informa una boleta nueva (condición 1).
	boleta2 := comprobanteBeta(domain.TipoBoleta, "B001", base+1, ahora)
	rc := firmar(ubl.GenerarResumen(ubl.IDResumen("RC", hoy, corr), hoy, hoy, ruc, razon,
		[]ubl.LineaResumen{{Comprobante: boleta2}}))
	ticket, err := client.EnviarResumen(ctx, rc)
	if err != nil {
		t.Fatalf("sendSummary RC: %v", err)
	}
	r := esperarTicket(ticket)
	t.Logf("resumen RC ticket %s: %s %s %s", ticket, r.Estado, r.Codigo, r.Mensaje)
	if r.Estado != ports.TicketAceptado {
		t.Fatalf("SUNAT no aceptó el resumen: %s %s", r.Codigo, r.Mensaje)
	}

	pausa()
	// Comunicación de baja de la factura aceptada.
	ra := firmar(ubl.GenerarBaja(ubl.IDResumen("RA", hoy, corr), hoy, hoy, ruc, razon,
		[]ubl.LineaBaja{{Serie: factura.Serie, Numero: factura.Numero, Motivo: "ERROR EN EL MONTO"}}))
	ticket, err = client.EnviarResumen(ctx, ra)
	if err != nil {
		t.Fatalf("sendSummary RA: %v", err)
	}
	r = esperarTicket(ticket)
	t.Logf("baja RA ticket %s: %s %s %s", ticket, r.Estado, r.Codigo, r.Mensaje)
	if r.Estado != ports.TicketAceptado {
		t.Fatalf("SUNAT no aceptó la baja: %s %s", r.Codigo, r.Mensaje)
	}
}

func comprobanteBeta(tipo domain.TipoComprobante, serie string, numero int64, emision time.Time) *domain.Comprobante {
	d := decimal.RequireFromString
	return &domain.Comprobante{
		ID: fmt.Sprintf("beta-%s-%d", serie, numero), Tipo: tipo, Serie: serie, Numero: numero,
		CreadoEn:   emision,
		ValorVenta: d("100.00"), IGV: d("18.00"), Total: d("118.00"),
		Lineas: []domain.LineaComprobante{{
			ProductoID: "p1", Codigo: "P001", Descripcion: "PRODUCTO DE PRUEBA", Unidad: "NIU",
			Cantidad: 1, PrecioUnit: d("118.00"), Afectacion: domain.AfectacionGravado,
			ValorVenta: d("100.00"), IGV: d("18.00"), Total: d("118.00"),
		}},
	}
}
