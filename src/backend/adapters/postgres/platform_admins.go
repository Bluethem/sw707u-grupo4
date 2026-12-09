package postgres

import (
	"context"
	"errors"
	"fmt"

	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PlatformAdminRepository struct {
	pool *pgxpool.Pool
}

func NewPlatformAdminRepository(pool *pgxpool.Pool) *PlatformAdminRepository {
	return &PlatformAdminRepository{pool: pool}
}

func (r *PlatformAdminRepository) ObtenerPorEmail(ctx context.Context, email string) (*plataformadomain.Admin, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, nombre, activo, creado_en
		FROM platform_admins WHERE email = $1`, email)
	admin, err := scanPlatformAdmin(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("obtener platform admin: %w", err)
	}
	return admin, nil
}

func (r *PlatformAdminRepository) ObtenerPorID(ctx context.Context, id string) (*plataformadomain.Admin, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, nombre, activo, creado_en
		FROM platform_admins WHERE id = $1`, id)
	admin, err := scanPlatformAdmin(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("obtener platform admin: %w", err)
	}
	return admin, nil
}

func (r *PlatformAdminRepository) ListarActivos(ctx context.Context) ([]plataformadomain.Admin, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, email, password_hash, nombre, activo, creado_en
		FROM platform_admins WHERE activo ORDER BY creado_en`)
	if err != nil {
		return nil, fmt.Errorf("listar platform admins: %w", err)
	}
	defer rows.Close()
	out := make([]plataformadomain.Admin, 0)
	for rows.Next() {
		admin, err := scanPlatformAdmin(rows)
		if err != nil {
			return nil, fmt.Errorf("leer platform admin: %w", err)
		}
		out = append(out, *admin)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listar platform admins: %w", err)
	}
	return out, nil
}

func (r *PlatformAdminRepository) Crear(ctx context.Context, admin plataformadomain.Admin) (plataformadomain.Admin, error) {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO platform_admins (id, email, password_hash, nombre, activo)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING creado_en`,
		admin.ID, admin.Email, admin.PasswordHash, admin.Nombre, admin.Activo,
	).Scan(&admin.CreadoEn)
	if err != nil {
		return plataformadomain.Admin{}, fmt.Errorf("crear platform admin: %w", err)
	}
	return admin, nil
}

func (r *PlatformAdminRepository) Actualizar(ctx context.Context, admin plataformadomain.Admin) error {
	if _, err := r.pool.Exec(ctx, `
		UPDATE platform_admins
		SET email = $2, password_hash = $3, nombre = $4, activo = $5
		WHERE id = $1`,
		admin.ID, admin.Email, admin.PasswordHash, admin.Nombre, admin.Activo,
	); err != nil {
		return fmt.Errorf("actualizar platform admin: %w", err)
	}
	return nil
}

type platformAdminScanner interface {
	Scan(dest ...any) error
}

func scanPlatformAdmin(row platformAdminScanner) (*plataformadomain.Admin, error) {
	var admin plataformadomain.Admin
	if err := row.Scan(
		&admin.ID, &admin.Email, &admin.PasswordHash,
		&admin.Nombre, &admin.Activo, &admin.CreadoEn,
	); err != nil {
		return nil, err
	}
	return &admin, nil
}
