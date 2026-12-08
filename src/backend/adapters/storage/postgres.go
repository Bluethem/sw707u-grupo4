package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNoEncontrado = errors.New("blob no encontrado")

type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

func (p *Postgres) Guardar(ctx context.Context, key string, data []byte) error {
	if _, err := p.pool.Exec(ctx, `
		INSERT INTO blobs (key, data, actualizado_en)
		VALUES ($1, $2, now())
		ON CONFLICT (key) DO UPDATE SET data = EXCLUDED.data, actualizado_en = now()`,
		key, data,
	); err != nil {
		return fmt.Errorf("storage postgres guardar %q: %w", key, err)
	}
	return nil
}

func (p *Postgres) Leer(ctx context.Context, key string) ([]byte, error) {
	var data []byte
	err := p.pool.QueryRow(ctx, `SELECT data FROM blobs WHERE key = $1`, key).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("storage postgres leer %q: %w", key, ErrNoEncontrado)
	}
	if err != nil {
		return nil, fmt.Errorf("storage postgres leer %q: %w", key, err)
	}
	return data, nil
}

var _ ports.StoragePort = (*Postgres)(nil)
