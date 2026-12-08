package sunat_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/config"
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

func betaCreds() *ports.SunatCredenciales {
	return &ports.SunatCredenciales{
		EmpresaID: "e1", RUC: "20123456789", SOLUser: "MODDATOS", SOLPassword: "clave",
		Env: "beta", MinInterval: 30 * time.Second, MaxEnviosDia: 100, Activo: true,
		ActualizadoEn: time.Unix(1000, 0),
	}
}

func TestTenantResolver_GatewayFor_UsesTenantClient(t *testing.T) {
	r := &sunat.TenantResolver{Repo: &fakeCredsRepo{creds: betaCreds()}}

	got, err := r.GatewayFor(context.Background(), "e1")
	if err != nil {
		t.Fatalf("GatewayFor: %v", err)
	}
	client, ok := got.(*sunat.Client)
	if !ok {
		t.Fatalf("GatewayFor returned %T want *sunat.Client", got)
	}
	if client.RUC != "20123456789" || client.SOLUser != "MODDATOS" {
		t.Fatalf("client ruc=%q user=%q", client.RUC, client.SOLUser)
	}
	if client.Endpoint != config.DefaultSunatBetaURL {
		t.Fatalf("endpoint=%q want beta", client.Endpoint)
	}
}

func TestTenantResolver_GatewayFor_ProductionRequiresAllow(t *testing.T) {
	creds := betaCreds()
	creds.Env = "production"
	r := &sunat.TenantResolver{Repo: &fakeCredsRepo{creds: creds}}

	if _, err := r.GatewayFor(context.Background(), "e1"); err == nil {
		t.Fatal("expected error for production without allow flag")
	}

	r.AllowProduction = true
	got, err := r.GatewayFor(context.Background(), "e1")
	if err != nil {
		t.Fatalf("GatewayFor: %v", err)
	}
	if got.(*sunat.Client).Endpoint != config.DefaultSunatProdURL {
		t.Fatalf("endpoint=%q want production", got.(*sunat.Client).Endpoint)
	}
}

func TestTenantResolver_GatewayFor_RejectsUnknownEnv(t *testing.T) {
	creds := betaCreds()
	creds.Env = "staging"
	r := &sunat.TenantResolver{Repo: &fakeCredsRepo{creds: creds}}

	if _, err := r.GatewayFor(context.Background(), "e1"); err == nil {
		t.Fatal("expected error for unknown env")
	}
}

func TestTenantResolver_GatewayFor_Fallback(t *testing.T) {
	r := &sunat.TenantResolver{Repo: &fakeCredsRepo{}, Fallback: sunat.NewFake(sunat.ModeAccept)}

	got, err := r.GatewayFor(context.Background(), "e1")
	if err != nil {
		t.Fatalf("GatewayFor: %v", err)
	}
	if _, ok := got.(*sunat.Fake); !ok {
		t.Fatalf("GatewayFor returned %T want *sunat.Fake", got)
	}
}

func TestTenantResolver_GatewayFor_ErrorWithoutCreds(t *testing.T) {
	r := &sunat.TenantResolver{Repo: &fakeCredsRepo{}}

	_, err := r.GatewayFor(context.Background(), "e1")
	if !errors.Is(err, ports.ErrCredencialesNoConfiguradas) {
		t.Fatalf("err=%v want ErrCredencialesNoConfiguradas", err)
	}
}

func TestTenantResolver_GatewayFor_CachesUntilVersionChanges(t *testing.T) {
	repo := &fakeCredsRepo{creds: betaCreds()}
	r := &sunat.TenantResolver{Repo: repo}

	first, err := r.GatewayFor(context.Background(), "e1")
	if err != nil {
		t.Fatalf("GatewayFor first: %v", err)
	}
	second, err := r.GatewayFor(context.Background(), "e1")
	if err != nil {
		t.Fatalf("GatewayFor second: %v", err)
	}
	if first != second {
		t.Fatal("expected cached client to be reused")
	}

	updated := betaCreds()
	updated.SOLPassword = "nueva"
	updated.ActualizadoEn = time.Unix(2000, 0)
	repo.creds = updated

	third, err := r.GatewayFor(context.Background(), "e1")
	if err != nil {
		t.Fatalf("GatewayFor third: %v", err)
	}
	if third == first {
		t.Fatal("expected a new client after credentials update")
	}
	if third.(*sunat.Client).SOLPassword != "nueva" {
		t.Fatal("client did not pick up updated password")
	}
}
