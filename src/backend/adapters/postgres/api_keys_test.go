package postgres

import (
	"context"
	"testing"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/google/uuid"
)

func TestAPIKeysRepository(t *testing.T) {
	ctx := context.Background()
	pool := newComprobanteTestPool(t, ctx)

	empresaID := uuid.NewString()
	if _, err := pool.Exec(ctx,
		`INSERT INTO empresas (id, ruc, razon_social) VALUES ($1, $2, $3)`,
		empresaID, rucUnico(t, empresaID), "Tenant api keys",
	); err != nil {
		t.Fatalf("insertar empresa: %v", err)
	}

	repo := NewAPIKeysRepository(pool)
	usuarioID := uuid.NewString()
	usuarioEmail := "dev-" + usuarioID + "@empresa.test"
	if _, err := pool.Exec(ctx, `
		INSERT INTO usuarios (id, empresa_id, email, password_hash, nombre, rol, activo)
		VALUES ($1, $2, $3, 'hash', 'Dev', 'desarrollador', true)`,
		usuarioID, empresaID, usuarioEmail,
	); err != nil {
		t.Fatalf("insertar usuario: %v", err)
	}
	hash := platformauth.HashAPIKey("ff_secreta")
	info := platformauth.APIKeyInfo{
		ID: uuid.NewString(), EmpresaID: empresaID, Nombre: "tercero",
		KeyPrefix: "ff_secre", RateLimitPerMin: 30, DailyRequestLimit: 500,
		Scopes: []string{platformauth.ScopeComprobantesWrite, platformauth.ScopeCatalogoRead},
		Activo: true, CreadoPor: &usuarioID,
	}

	created, err := repo.Crear(ctx, info, hash)
	if err != nil {
		t.Fatalf("Crear: %v", err)
	}
	if created.ID != info.ID || created.CreadoEn.IsZero() {
		t.Fatalf("created=%+v", created)
	}

	got, err := repo.ObtenerPorHash(ctx, hash)
	if err != nil {
		t.Fatalf("ObtenerPorHash: %v", err)
	}
	if got == nil {
		t.Fatal("ObtenerPorHash returned nil")
	}
	if got.ID != info.ID || got.EmpresaID != empresaID || !got.Activo || got.RateLimitPerMin != 30 {
		t.Fatalf("got=%+v", got)
	}
	if got.DailyRequestLimit != 500 || len(got.Scopes) != 2 {
		t.Fatalf("scopes/limite no persistidos: %+v", got)
	}
	if got.CreadoPor == nil || *got.CreadoPor != usuarioID || got.CreadoPorEmail != usuarioEmail {
		t.Fatalf("creado_por no persistido: %+v", got)
	}
	if got.UltimoUsoEn != nil {
		t.Fatalf("UltimoUsoEn=%v want nil", got.UltimoUsoEn)
	}

	if err := repo.MarcarUso(ctx, info.ID); err != nil {
		t.Fatalf("MarcarUso: %v", err)
	}
	got, err = repo.ObtenerPorHash(ctx, hash)
	if err != nil {
		t.Fatalf("ObtenerPorHash after uso: %v", err)
	}
	if got.UltimoUsoEn == nil {
		t.Fatal("UltimoUsoEn no se actualizó")
	}

	list, err := repo.Listar(ctx, empresaID)
	if err != nil {
		t.Fatalf("Listar: %v", err)
	}
	if len(list) != 1 || list[0].ID != info.ID {
		t.Fatalf("list=%+v", list)
	}

	if err := repo.Desactivar(ctx, empresaID, info.ID); err != nil {
		t.Fatalf("Desactivar: %v", err)
	}
	got, err = repo.ObtenerPorHash(ctx, hash)
	if err != nil {
		t.Fatalf("ObtenerPorHash after desactivar: %v", err)
	}
	if got.Activo {
		t.Fatal("la key sigue activa")
	}

	missing, err := repo.ObtenerPorHash(ctx, platformauth.HashAPIKey("ff_no_existe"))
	if err != nil {
		t.Fatalf("ObtenerPorHash missing: %v", err)
	}
	if missing != nil {
		t.Fatalf("missing=%+v want nil", missing)
	}
}
