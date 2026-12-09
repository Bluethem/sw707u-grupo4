package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AuditoriaPlataformaRepository struct {
	pool *pgxpool.Pool
}

func NewAuditoriaPlataformaRepository(pool *pgxpool.Pool) *AuditoriaPlataformaRepository {
	return &AuditoriaPlataformaRepository{pool: pool}
}

func (r *AuditoriaPlataformaRepository) Registrar(ctx context.Context, registro plataformadomain.AuditoriaPlataforma) error {
	detalle, err := json.Marshal(registro.Detalle)
	if err != nil {
		return fmt.Errorf("serializar auditoria plataforma: %w", err)
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO auditoria_plataforma
			(id, actor_id, actor_email, accion, entidad, entidad_id, detalle)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		registro.ID, registro.ActorID, registro.ActorEmail, registro.Accion,
		registro.Entidad, registro.EntidadID, detalle,
	)
	if err != nil {
		return fmt.Errorf("registrar auditoria plataforma: %w", err)
	}
	return nil
}

func (r *AuditoriaPlataformaRepository) Listar(ctx context.Context, limit int) ([]plataformadomain.AuditoriaPlataforma, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, actor_id, actor_email, accion, entidad, entidad_id, detalle, creado_en
		FROM auditoria_plataforma
		ORDER BY creado_en DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("listar auditoria plataforma: %w", err)
	}
	defer rows.Close()
	out := make([]plataformadomain.AuditoriaPlataforma, 0)
	for rows.Next() {
		var a plataformadomain.AuditoriaPlataforma
		var detalle []byte
		if err := rows.Scan(
			&a.ID, &a.ActorID, &a.ActorEmail, &a.Accion,
			&a.Entidad, &a.EntidadID, &detalle, &a.CreadoEn,
		); err != nil {
			return nil, fmt.Errorf("leer auditoria plataforma: %w", err)
		}
		if len(detalle) > 0 {
			_ = json.Unmarshal(detalle, &a.Detalle)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listar auditoria plataforma: %w", err)
	}
	return out, nil
}
