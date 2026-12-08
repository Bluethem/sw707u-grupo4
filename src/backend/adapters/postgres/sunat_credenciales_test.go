package postgres

import (
	"bytes"
	"context"
	"encoding/base64"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/secrets"
	"github.com/google/uuid"
)

func testSecretsKey() string {
	raw := bytes.Repeat([]byte{0x42}, 32)
	return base64.StdEncoding.EncodeToString(raw)
}

func TestSunatCredencialesRepository_RoundTrip(t *testing.T) {
	ctx := context.Background()
	pool := newComprobanteTestPool(t, ctx)

	empresaID := uuid.NewString()
	if _, err := pool.Exec(ctx,
		`INSERT INTO empresas (id, ruc, razon_social) VALUES ($1, $2, $3)`,
		empresaID, rucUnico(t, empresaID), "Tenant creds",
	); err != nil {
		t.Fatalf("insertar empresa: %v", err)
	}

	cipher, err := secrets.NewCipher(testSecretsKey())
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	repo := NewSunatCredencialesRepository(pool, cipher)

	creds := ports.SunatCredenciales{
		EmpresaID: empresaID, RUC: "20123456789", SOLUser: "MODDATOS", SOLPassword: "sol-secreta",
		CertPFX: []byte("pfx-binario"), CertPassword: "pfx-pass", Env: "beta",
		MinInterval: 30 * time.Second, MaxEnviosDia: 100, Activo: true,
	}
	if err := repo.Guardar(ctx, creds); err != nil {
		t.Fatalf("Guardar: %v", err)
	}

	got, err := repo.Obtener(ctx, empresaID)
	if err != nil {
		t.Fatalf("Obtener: %v", err)
	}
	if got == nil {
		t.Fatal("Obtener returned nil")
	}
	if got.SOLPassword != creds.SOLPassword || got.CertPassword != creds.CertPassword {
		t.Fatal("secretos no descifrados correctamente")
	}
	if !bytes.Equal(got.CertPFX, creds.CertPFX) {
		t.Fatal("certificado no descifrado correctamente")
	}
	if got.Env != "beta" || got.MaxEnviosDia != 100 || !got.Activo {
		t.Fatalf("metadatos: env=%q max=%d activo=%v", got.Env, got.MaxEnviosDia, got.Activo)
	}
	if got.ActualizadoEn.IsZero() {
		t.Fatal("ActualizadoEn vacío")
	}

	var solEnc, certEnc []byte
	if err := pool.QueryRow(ctx,
		`SELECT sol_password_enc, cert_pfx_enc FROM empresa_sunat_credenciales WHERE empresa_id = $1`,
		empresaID,
	).Scan(&solEnc, &certEnc); err != nil {
		t.Fatalf("leer cifrados: %v", err)
	}
	if bytes.Equal(solEnc, []byte(creds.SOLPassword)) {
		t.Fatal("sol_password_enc está en texto plano")
	}
	if bytes.Equal(certEnc, creds.CertPFX) {
		t.Fatal("cert_pfx_enc está en texto plano")
	}

	time.Sleep(2 * time.Millisecond)
	creds.SOLPassword = "nueva"
	if err := repo.Guardar(ctx, creds); err != nil {
		t.Fatalf("Guardar update: %v", err)
	}
	updated, err := repo.Obtener(ctx, empresaID)
	if err != nil {
		t.Fatalf("Obtener update: %v", err)
	}
	if updated.SOLPassword != "nueva" {
		t.Fatalf("SOLPassword=%q want nueva", updated.SOLPassword)
	}
	if !updated.ActualizadoEn.After(got.ActualizadoEn) {
		t.Fatal("ActualizadoEn no avanzó tras el update")
	}
}

func TestSunatCredencialesRepository_ObtenerMissing(t *testing.T) {
	ctx := context.Background()
	pool := newComprobanteTestPool(t, ctx)
	cipher, err := secrets.NewCipher(testSecretsKey())
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	repo := NewSunatCredencialesRepository(pool, cipher)

	got, err := repo.Obtener(ctx, uuid.NewString())
	if err != nil {
		t.Fatalf("Obtener: %v", err)
	}
	if got != nil {
		t.Fatalf("Obtener missing=%+v want nil", got)
	}
}

func TestSunatCredencialesRepository_Eliminar(t *testing.T) {
	ctx := context.Background()
	pool := newComprobanteTestPool(t, ctx)

	empresaID := uuid.NewString()
	if _, err := pool.Exec(ctx,
		`INSERT INTO empresas (id, ruc, razon_social) VALUES ($1, $2, $3)`,
		empresaID, rucUnico(t, empresaID), "Tenant delete",
	); err != nil {
		t.Fatalf("insertar empresa: %v", err)
	}
	cipher, err := secrets.NewCipher(testSecretsKey())
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	repo := NewSunatCredencialesRepository(pool, cipher)
	if err := repo.Guardar(ctx, ports.SunatCredenciales{
		EmpresaID: empresaID, RUC: "20123456789", SOLUser: "U", SOLPassword: "P",
		CertPFX: []byte("pfx"), CertPassword: "cp", Env: "beta",
		MinInterval: 30 * time.Second, MaxEnviosDia: 10, Activo: true,
	}); err != nil {
		t.Fatalf("Guardar: %v", err)
	}
	if err := repo.Eliminar(ctx, empresaID); err != nil {
		t.Fatalf("Eliminar: %v", err)
	}
	got, err := repo.Obtener(ctx, empresaID)
	if err != nil {
		t.Fatalf("Obtener: %v", err)
	}
	if got != nil {
		t.Fatal("credenciales siguen presentes tras Eliminar")
	}
}
