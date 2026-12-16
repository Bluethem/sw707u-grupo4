package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ObtenerLogoEmpresa devuelve el logo (data URL) de la empresa, o nil si no tiene.
func (r *PerfilesRepository) ObtenerLogoEmpresa(ctx context.Context, empresaID string) (*string, error) {
	var logo string
	err := r.pool.QueryRow(ctx, `SELECT logo FROM empresa_logos WHERE empresa_id = $1`, empresaID).Scan(&logo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("obtener logo de empresa: %w", err)
	}
	return &logo, nil
}

// GuardarLogoEmpresa fija (logo != nil) o quita (logo == nil) el logo y deja
// el cambio en la auditoría de la empresa, en la misma transacción.
func (r *PerfilesRepository) GuardarLogoEmpresa(ctx context.Context, empresaID, actorID string, logo *string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("guardar logo: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	accion := "empresa.logo_actualizado"
	if logo == nil {
		accion = "empresa.logo_eliminado"
		if _, err := tx.Exec(ctx, `DELETE FROM empresa_logos WHERE empresa_id = $1`, empresaID); err != nil {
			return fmt.Errorf("quitar logo: %w", err)
		}
	} else if _, err := tx.Exec(ctx, `
		INSERT INTO empresa_logos (empresa_id, logo) VALUES ($1, $2)
		ON CONFLICT (empresa_id) DO UPDATE SET logo = EXCLUDED.logo, actualizado_en = now()`,
		empresaID, *logo); err != nil {
		return fmt.Errorf("guardar logo: %w", err)
	}
	detalle, _ := json.Marshal(map[string]any{"bytes": len(deref(logo))})
	if _, err := tx.Exec(ctx, `
		INSERT INTO auditoria (empresa_id, actor_id, accion, recurso_tipo, recurso_id, detalle)
		VALUES ($1, $2, $3, 'empresa', $1, $4)`, empresaID, actorID, accion, detalle); err != nil {
		return fmt.Errorf("auditar logo: %w", err)
	}
	return tx.Commit(ctx)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
