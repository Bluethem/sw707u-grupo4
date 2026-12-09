package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres/migrate"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/config"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// cmd/superadmin crea o actualiza el primer superadmin bajo una empresa ya
// existente. Es idempotente: se puede correr en cada despliegue.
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
	empresaID := getenv("SUPERADMIN_EMPRESA_ID", "")
	empresaRUC := getenv("SUPERADMIN_EMPRESA_RUC", "")

	if email == "" || password == "" {
		return fmt.Errorf("SUPERADMIN_EMAIL y SUPERADMIN_PASSWORD son requeridos")
	}
	if err := gestiondomain.ValidarEmail(email); err != nil {
		return err
	}
	if empresaID == "" {
		if empresaRUC == "" {
			return fmt.Errorf("indica SUPERADMIN_EMPRESA_ID o SUPERADMIN_EMPRESA_RUC")
		}
		if err := pool.QueryRow(ctx, `SELECT id FROM empresas WHERE ruc = $1`, empresaRUC).Scan(&empresaID); err != nil {
			return fmt.Errorf("buscar empresa por RUC: %w", err)
		}
	} else {
		var existe bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM empresas WHERE id = $1)`, empresaID).Scan(&existe); err != nil {
			return fmt.Errorf("verificar empresa: %w", err)
		}
		if !existe {
			return fmt.Errorf("la empresa %s no existe", empresaID)
		}
	}

	hash, err := platformauth.HashPassword(password)
	if err != nil {
		return err
	}
	usuarios := postgres.NewUsuarioRepository(pool)
	existente, err := usuarios.ObtenerPorEmail(ctx, email)
	if err == nil {
		existente.PasswordHash = hash
		existente.Rol = gestiondomain.RolSuperadmin
		existente.Activo = true
		if nombre != "" {
			existente.Nombre = nombre
		}
		if _, err := usuarios.Actualizar(ctx, existente); err != nil {
			return fmt.Errorf("actualizar superadmin: %w", err)
		}
		fmt.Printf("Superadmin actualizado: %s (empresa %s)\n", email, existente.EmpresaID)
		return nil
	}
	if !errors.Is(err, gestiondomain.ErrNoEncontrado) {
		return fmt.Errorf("buscar usuario: %w", err)
	}
	creado, err := usuarios.Crear(ctx, gestiondomain.Usuario{
		ID: uuid.NewString(), EmpresaID: empresaID, Email: email,
		PasswordHash: hash, Nombre: nombre, Rol: gestiondomain.RolSuperadmin, Activo: true,
	})
	if err != nil {
		return fmt.Errorf("crear superadmin: %w", err)
	}
	fmt.Printf("Superadmin creado: %s (empresa %s, id %s)\n", creado.Email, creado.EmpresaID, creado.ID)
	return nil
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
