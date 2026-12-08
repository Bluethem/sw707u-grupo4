package storage_test

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres/migrate"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL no configurado")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("conectar postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}
	if err := migrate.Up(ctx, pool); err != nil {
		t.Fatalf("migrar: %v", err)
	}
	return pool
}

func TestPostgresStorage_RoundTrip(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	store := storage.NewPostgres(pool)

	key := "test-blob-" + time.Now().Format("20060102150405.000000000")
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM blobs WHERE key = $1`, key) })

	data := []byte("contenido xml firmado")
	if err := store.Guardar(ctx, key, data); err != nil {
		t.Fatalf("Guardar: %v", err)
	}
	got, err := store.Leer(ctx, key)
	if err != nil {
		t.Fatalf("Leer: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("Leer=%q want %q", got, data)
	}

	if err := store.Guardar(ctx, key, []byte("nuevo contenido")); err != nil {
		t.Fatalf("Guardar overwrite: %v", err)
	}
	got, err = store.Leer(ctx, key)
	if err != nil {
		t.Fatalf("Leer overwrite: %v", err)
	}
	if string(got) != "nuevo contenido" {
		t.Fatalf("Leer=%q want nuevo contenido", got)
	}

	if _, err := store.Leer(ctx, key+"-missing"); err == nil {
		t.Fatal("expected error for missing blob")
	}
}
