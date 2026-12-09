package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres/migrate"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/config"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// cmd/superadmin crea o actualiza un superadmin de plataforma. No requiere
// empresa: el superadmin no pertenece a ningún tenant.
func main() {
	if err := run(); err != nil {
		log.Fatalf("superadmin: %v", err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("postgres ping: %w", err)
	}
	if err := migrate.Up(ctx, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	email := gestiondomain.NormalizarEmail(getenv("SUPERADMIN_EMAIL", ""))
	password := os.Getenv("SUPERADMIN_PASSWORD")
	nombre := getenv("SUPERADMIN_NOMBRE", "Superadmin")
	if email == "" || password == "" {
		return fmt.Errorf("SUPERADMIN_EMAIL y SUPERADMIN_PASSWORD son requeridos")
	}
	if err := gestiondomain.ValidarEmail(email); err != nil {
		return err
	}

	hash, err := platformauth.HashPassword(password)
	if err != nil {
		return err
	}
	repo := postgres.NewPlatformAdminRepository(pool)
	existente, err := repo.ObtenerPorEmail(ctx, email)
	if err == nil && existente != nil {
		existente.PasswordHash = hash
		existente.Nombre = nombre
		existente.Activo = true
		if err := repo.Actualizar(ctx, *existente); err != nil {
			return fmt.Errorf("actualizar superadmin: %w", err)
		}
		fmt.Printf("Superadmin actualizado: %s (id %s)\n", email, existente.ID)
		return nil
	}
	if err != nil {
		return fmt.Errorf("buscar superadmin: %w", err)
	}
	creado, err := repo.Crear(ctx, plataformadomain.Admin{
		ID: uuid.NewString(), Email: email, PasswordHash: hash,
		Nombre: nombre, Activo: true,
	})
	if err != nil {
		return fmt.Errorf("crear superadmin: %w", err)
	}
	fmt.Printf("Superadmin creado: %s (id %s)\n", creado.Email, creado.ID)
	return nil
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
