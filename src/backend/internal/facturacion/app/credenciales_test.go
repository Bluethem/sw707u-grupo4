package app_test

import (
	"context"
	"testing"
	"time"

	factapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/app"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
)

type credsRepoFake struct {
	existing *ports.SunatCredenciales
	saved    *ports.SunatCredenciales
	deleted  bool
}

func (f *credsRepoFake) Obtener(context.Context, string) (*ports.SunatCredenciales, error) {
	return f.existing, nil
}

func (f *credsRepoFake) Guardar(_ context.Context, c ports.SunatCredenciales) error {
	f.saved = &c
	return nil
}

func (f *credsRepoFake) Eliminar(context.Context, string) error {
	f.deleted = true
	return nil
}

func ptr(s string) *string { return &s }

const rucValido = "20100070970"

func TestCredencialesSunat_Guardar_FirstSave(t *testing.T) {
	repo := &credsRepoFake{}
	svc := &factapp.CredencialesSunat{Repo: repo}

	err := svc.Guardar(context.Background(), "e1", factapp.GuardarCredencialesInput{
		RUC: rucValido, SOLUser: "MODDATOS", SOLPassword: ptr("clave-sol"),
		CertPFX: []byte("pfx"), CertPassword: ptr("clave-pfx"), Env: "beta",
	})
	if err != nil {
		t.Fatalf("Guardar: %v", err)
	}
	if repo.saved == nil {
		t.Fatal("no se guardó")
	}
	if repo.saved.RUC != rucValido || repo.saved.SOLUser != "MODDATOS" {
		t.Fatalf("creds=%+v", repo.saved)
	}
	if !repo.saved.Activo {
		t.Fatal("una credencial nueva debe quedar activa")
	}
	if repo.saved.MinInterval != 30*time.Second {
		t.Fatalf("MinInterval=%v want 30s", repo.saved.MinInterval)
	}
	if repo.saved.MaxEnviosDia != 200 {
		t.Fatalf("MaxEnviosDia=%d want 200", repo.saved.MaxEnviosDia)
	}
}

func TestCredencialesSunat_Guardar_RejectsInvalidRUC(t *testing.T) {
	svc := &factapp.CredencialesSunat{Repo: &credsRepoFake{}}
	err := svc.Guardar(context.Background(), "e1", factapp.GuardarCredencialesInput{
		RUC: "123", SOLUser: "U", SOLPassword: ptr("p"),
		CertPFX: []byte("pfx"), CertPassword: ptr("cp"), Env: "beta",
	})
	if err == nil {
		t.Fatal("expected error for invalid RUC")
	}
}

func TestCredencialesSunat_Guardar_RequiresCertOnFirstSave(t *testing.T) {
	svc := &factapp.CredencialesSunat{Repo: &credsRepoFake{}}
	err := svc.Guardar(context.Background(), "e1", factapp.GuardarCredencialesInput{
		RUC: rucValido, SOLUser: "U", SOLPassword: ptr("p"), Env: "beta",
	})
	if err == nil {
		t.Fatal("expected error without certificate")
	}
}

func TestCredencialesSunat_Guardar_KeepsExistingSecrets(t *testing.T) {
	repo := &credsRepoFake{existing: &ports.SunatCredenciales{
		EmpresaID: "e1", RUC: rucValido, SOLUser: "MODDATOS", SOLPassword: "old-sol",
		CertPFX: []byte("old-pfx"), CertPassword: "old-pfx-pass", Env: "beta",
		MinInterval: 30 * time.Second, MaxEnviosDia: 100, Activo: true,
	}}
	svc := &factapp.CredencialesSunat{Repo: repo}

	err := svc.Guardar(context.Background(), "e1", factapp.GuardarCredencialesInput{
		SOLPassword: ptr("new-sol"),
	})
	if err != nil {
		t.Fatalf("Guardar: %v", err)
	}
	if repo.saved.SOLPassword != "new-sol" {
		t.Fatalf("SOLPassword=%q", repo.saved.SOLPassword)
	}
	if string(repo.saved.CertPFX) != "old-pfx" || repo.saved.CertPassword != "old-pfx-pass" {
		t.Fatal("no se conservó el certificado existente")
	}
	if repo.saved.RUC != rucValido || repo.saved.SOLUser != "MODDATOS" {
		t.Fatal("no se conservaron los datos existentes")
	}
}

func TestCredencialesSunat_Guardar_RejectsProductionWithoutAllow(t *testing.T) {
	svc := &factapp.CredencialesSunat{Repo: &credsRepoFake{}, AllowProduction: false}
	err := svc.Guardar(context.Background(), "e1", factapp.GuardarCredencialesInput{
		RUC: rucValido, SOLUser: "U", SOLPassword: ptr("p"),
		CertPFX: []byte("pfx"), CertPassword: ptr("cp"), Env: "production",
	})
	if err == nil {
		t.Fatal("expected error for production without allow")
	}

	svc.AllowProduction = true
	if err := svc.Guardar(context.Background(), "e1", factapp.GuardarCredencialesInput{
		RUC: rucValido, SOLUser: "U", SOLPassword: ptr("p"),
		CertPFX: []byte("pfx"), CertPassword: ptr("cp"), Env: "production",
	}); err != nil {
		t.Fatalf("Guardar production: %v", err)
	}
}

func TestCredencialesSunat_Estado_NoExponeSecretos(t *testing.T) {
	repo := &credsRepoFake{existing: &ports.SunatCredenciales{
		EmpresaID: "e1", RUC: rucValido, SOLUser: "MODDATOS", SOLPassword: "secreto",
		CertPFX: []byte("pfx"), CertPassword: "secreto", Env: "beta",
		MinInterval: 30 * time.Second, MaxEnviosDia: 100, Activo: true,
		ActualizadoEn: time.Unix(1000, 0),
	}}
	svc := &factapp.CredencialesSunat{Repo: repo}

	estado, err := svc.Estado(context.Background(), "e1")
	if err != nil {
		t.Fatalf("Estado: %v", err)
	}
	if !estado.Configurado || !estado.CertificadoCargado {
		t.Fatalf("estado=%+v", estado)
	}
	if estado.RUC != rucValido || estado.SOLUser != "MODDATOS" {
		t.Fatalf("estado=%+v", estado)
	}
}

func TestCredencialesSunat_Estado_SinConfigurar(t *testing.T) {
	svc := &factapp.CredencialesSunat{Repo: &credsRepoFake{}}
	estado, err := svc.Estado(context.Background(), "e1")
	if err != nil {
		t.Fatalf("Estado: %v", err)
	}
	if estado.Configurado {
		t.Fatalf("estado=%+v", estado)
	}
}
