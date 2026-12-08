package firma_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/firma"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat/simulador"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
)

type fakeCredsRepo struct {
	creds *ports.SunatCredenciales
	err   error
}

func (f *fakeCredsRepo) Obtener(context.Context, string) (*ports.SunatCredenciales, error) {
	return f.creds, f.err
}

func (f *fakeCredsRepo) Guardar(context.Context, ports.SunatCredenciales) error { return nil }
func (f *fakeCredsRepo) Eliminar(context.Context, string) error                 { return nil }

func testPFX(t *testing.T) []byte {
	t.Helper()
	pfx, err := simulador.GenerarCertificadoPrueba("tenant-test", "clave-pfx", time.Hour)
	if err != nil {
		t.Fatalf("GenerarCertificadoPrueba: %v", err)
	}
	return pfx
}

func TestNewPKCS12FromBytes(t *testing.T) {
	pfx := testPFX(t)

	signer, err := firma.NewPKCS12FromBytes(pfx, "clave-pfx")
	if err != nil {
		t.Fatalf("NewPKCS12FromBytes: %v", err)
	}
	if signer == nil {
		t.Fatal("nil signer")
	}

	if _, err := firma.NewPKCS12FromBytes(pfx, "clave-mala"); err == nil {
		t.Fatal("expected error with wrong password")
	}
	if _, err := firma.NewPKCS12FromBytes(nil, "clave-pfx"); err == nil {
		t.Fatal("expected error with empty pfx")
	}
}

func TestTenantResolver_FirmaFor_UsesTenantCert(t *testing.T) {
	pfx := testPFX(t)
	repo := &fakeCredsRepo{creds: &ports.SunatCredenciales{
		EmpresaID: "e1", CertPFX: pfx, CertPassword: "clave-pfx", Activo: true,
	}}
	r := &firma.TenantResolver{Repo: repo}

	got, err := r.FirmaFor(context.Background(), "e1")
	if err != nil {
		t.Fatalf("FirmaFor: %v", err)
	}
	if _, ok := got.(*firma.PKCS12); !ok {
		t.Fatalf("FirmaFor returned %T want *firma.PKCS12", got)
	}
}

func TestTenantResolver_FirmaFor_Fallback(t *testing.T) {
	r := &firma.TenantResolver{Repo: &fakeCredsRepo{}, Fallback: firma.Fake{}}

	got, err := r.FirmaFor(context.Background(), "e1")
	if err != nil {
		t.Fatalf("FirmaFor: %v", err)
	}
	if _, ok := got.(firma.Fake); !ok {
		t.Fatalf("FirmaFor returned %T want firma.Fake", got)
	}
}

func TestTenantResolver_FirmaFor_ErrorWithoutCreds(t *testing.T) {
	r := &firma.TenantResolver{Repo: &fakeCredsRepo{}}

	_, err := r.FirmaFor(context.Background(), "e1")
	if !errors.Is(err, ports.ErrCredencialesNoConfiguradas) {
		t.Fatalf("err=%v want ErrCredencialesNoConfiguradas", err)
	}
}

func TestTenantResolver_FirmaFor_PropagatesRepoError(t *testing.T) {
	sentinel := errors.New("db caida")
	r := &firma.TenantResolver{Repo: &fakeCredsRepo{err: sentinel}}

	_, err := r.FirmaFor(context.Background(), "e1")
	if !errors.Is(err, sentinel) {
		t.Fatalf("err=%v want %v", err, sentinel)
	}
}
