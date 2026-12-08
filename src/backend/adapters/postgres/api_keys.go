package postgres

import (
	"context"
	"errors"
	"fmt"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type APIKeysRepository struct {
	pool *pgxpool.Pool
}

func NewAPIKeysRepository(pool *pgxpool.Pool) *APIKeysRepository {
	return &APIKeysRepository{pool: pool}
}

func (r *APIKeysRepository) Crear(ctx context.Context, info platformauth.APIKeyInfo, keyHash string) (platformauth.APIKeyInfo, error) {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO api_keys (id, empresa_id, nombre, key_hash, key_prefix, rate_limit_per_min, activo)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING creado_en`,
		info.ID, info.EmpresaID, info.Nombre, keyHash, info.KeyPrefix, info.RateLimitPerMin, info.Activo,
	).Scan(&info.CreadoEn)
	if err != nil {
		return platformauth.APIKeyInfo{}, fmt.Errorf("crear api key: %w", err)
	}
	return info, nil
}

func (r *APIKeysRepository) ObtenerPorHash(ctx context.Context, hash string) (*platformauth.APIKeyInfo, error) {
	var info platformauth.APIKeyInfo
	err := r.pool.QueryRow(ctx, `
		SELECT id, empresa_id, nombre, key_prefix, rate_limit_per_min, activo, creado_en, ultimo_uso_en
		FROM api_keys
		WHERE key_hash = $1`, hash).Scan(
		&info.ID, &info.EmpresaID, &info.Nombre, &info.KeyPrefix,
		&info.RateLimitPerMin, &info.Activo, &info.CreadoEn, &info.UltimoUsoEn,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("obtener api key: %w", err)
	}
	return &info, nil
}

func (r *APIKeysRepository) MarcarUso(ctx context.Context, id string) error {
	if _, err := r.pool.Exec(ctx,
		`UPDATE api_keys SET ultimo_uso_en = now() WHERE id = $1`, id,
	); err != nil {
		return fmt.Errorf("marcar uso api key: %w", err)
	}
	return nil
}

func (r *APIKeysRepository) Listar(ctx context.Context, empresaID string) ([]platformauth.APIKeyInfo, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, empresa_id, nombre, key_prefix, rate_limit_per_min, activo, creado_en, ultimo_uso_en
		FROM api_keys
		WHERE empresa_id = $1
		ORDER BY creado_en DESC`, empresaID)
	if err != nil {
		return nil, fmt.Errorf("listar api keys: %w", err)
	}
	defer rows.Close()

	var out []platformauth.APIKeyInfo
	for rows.Next() {
		var info platformauth.APIKeyInfo
		if err := rows.Scan(
			&info.ID, &info.EmpresaID, &info.Nombre, &info.KeyPrefix,
			&info.RateLimitPerMin, &info.Activo, &info.CreadoEn, &info.UltimoUsoEn,
		); err != nil {
			return nil, fmt.Errorf("leer api key: %w", err)
		}
		out = append(out, info)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listar api keys: %w", err)
	}
	return out, nil
}

func (r *APIKeysRepository) Desactivar(ctx context.Context, empresaID, id string) error {
	if _, err := r.pool.Exec(ctx,
		`UPDATE api_keys SET activo = false WHERE empresa_id = $1 AND id = $2`, empresaID, id,
	); err != nil {
		return fmt.Errorf("desactivar api key: %w", err)
	}
	return nil
}

var _ platformauth.APIKeyStore = (*APIKeysRepository)(nil)
