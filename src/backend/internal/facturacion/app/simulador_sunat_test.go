package app_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/firma"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/pdf"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/storage"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat/simulador"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
)

type empresaBD struct{}

func (empresaBD) Obtener(ctx context.Context, empresaID string) (string, string, error) {
	return empresaDesdeBD(ctx, empresaID)
}

// Flujo completo sin SUNAT: emisión con firma PKCS#12 real → outbox → worker →
// cliente SOAP real → simulador → CDR guardado y comprobante ACEPTADO.
func TestWorker_FlujoRealContraSimuladorSUNAT(t *testing.T) {
	seed(t, 10)

	pfx, err := simulador.GenerarCertificadoPrueba("test", "clave", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(t.TempDir(), "test.pfx")
	if err := os.WriteFile(certPath, pfx, 0o600); err != nil {
		t.Fatal(err)
	}
	firmador, err := firma.NewPKCS12FromFile(certPath, "clave")
	if err != nil {
		t.Fatal(err)
	}

	sim := simulador.Nuevo(simulador.Config{})
	srv := httptest.NewServer(sim)
	defer srv.Close()

	store := storage.NewFake()
	emisor := nuevoEmisor(pdf.Fake{})
	emisor.Firma = firmador
	emisor.Storage = store
	emisor.Empresas = empresaBD{}

	got, _, err := emisor.Emitir(context.Background(), comando("sim-flujo", 2))
	if err != nil {
		t.Fatalf("Emitir: %v", err)
	}

	proc := nuevoProcesadorSinRegenerar(nil)
	proc.Storage = store
	proc.Sunat = &sunat.Client{
		Endpoint: srv.URL + "/billService", RUC: "20100070970",
		SOLUser: "SIMULADOR", SOLPassword: "simulador", HTTPClient: srv.Client(),
	}
	if err := proc.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}

	if estado := queryString(t, `SELECT estado FROM comprobantes WHERE id=$1`, got.ID); estado != string(domain.EstadoAceptado) {
		t.Fatalf("estado = %q; want ACEPTADO", estado)
	}
	cdr, err := store.Leer(context.Background(), got.ID+".cdr")
	if err != nil {
		t.Fatalf("CDR no guardado: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(cdr), int64(len(cdr)))
	if err != nil || len(zr.File) != 1 {
		t.Fatalf("CDR no es el zip de SUNAT: %v", err)
	}
	rc, _ := zr.File[0].Open()
	contenido, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !strings.Contains(string(contenido), "<cbc:ResponseCode>0</cbc:ResponseCode>") ||
		!strings.Contains(string(contenido), "B001-1, ha sido aceptada") {
		t.Fatalf("CDR inesperado:\n%s", contenido)
	}
}

// gatewayOcupado responde siempre con el límite de ritmo local.
type gatewayOcupado struct{ llamadas int }

func (g *gatewayOcupado) Enviar(context.Context, string, []byte) (ports.SunatResult, error) {
	g.llamadas++
	return ports.SunatResult{}, sunat.ErrRateLimited
}
func (g *gatewayOcupado) EnviarBaja(context.Context, string, string) (ports.SunatResult, error) {
	return ports.SunatResult{}, sunat.ErrRateLimited
}
func (g *gatewayOcupado) EnviarResumen(context.Context, string, []byte) (ports.SunatResult, error) {
	return ports.SunatResult{}, sunat.ErrRateLimited
}

// Regresión: el límite de ritmo (SUNAT_MIN_INTERVAL) no es una falla. Antes
// gastaba un intento y, con varias ventas en el mismo lote, los trabajos
// quedaban fallidos en ~30 s sin haber llegado a SUNAT.
func TestWorker_LimiteDeRitmoNoGastaIntentos(t *testing.T) {
	seed(t, 10)
	got, _, err := nuevoEmisor(pdf.Fake{}).Emitir(context.Background(), comando("ritmo", 1))
	if err != nil {
		t.Fatalf("Emitir: %v", err)
	}
	proc := nuevoProcesador(sunat.NewFake(sunat.ModeAccept))
	gw := &gatewayOcupado{}
	proc.Sunat = gw
	if err := proc.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if gw.llamadas != 1 {
		t.Fatalf("llamadas = %d; want 1", gw.llamadas)
	}
	if n := queryInt64(t, `SELECT intentos FROM outbox_envios WHERE comprobante_id=$1`, got.ID); n != 0 {
		t.Fatalf("intentos = %d; el límite de ritmo no debe contar como intento", n)
	}
	if e := queryString(t, `SELECT estado FROM outbox_envios WHERE comprobante_id=$1`, got.ID); e != "pending" {
		t.Fatalf("outbox = %q; want pending", e)
	}
	if e := queryString(t, `SELECT estado FROM comprobantes WHERE id=$1`, got.ID); e != string(domain.EstadoPendiente) {
		t.Fatalf("comprobante = %q; want PENDIENTE", e)
	}
	if futuro := queryString(t, `SELECT (disponible_en > now())::text FROM outbox_envios WHERE comprobante_id=$1`, got.ID); futuro != "true" {
		t.Fatal("el trabajo debe reprogramarse para cuando se libere el turno")
	}
}
