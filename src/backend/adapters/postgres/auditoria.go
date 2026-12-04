package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	gestionapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/app"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AuditoriaRepository struct {
	pool *pgxpool.Pool
}

func NewAuditoriaRepository(pool *pgxpool.Pool) *AuditoriaRepository {
	return &AuditoriaRepository{pool: pool}
}

func (r *AuditoriaRepository) Registrar(ctx context.Context, e gestiondomain.Evento) error {
	detalle, err := json.Marshal(e.Detalle)
	if err != nil {
		return fmt.Errorf("codificar detalle de auditoria: %w", err)
	}
	if e.Detalle == nil {
		detalle = []byte("{}")
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO auditoria (empresa_id, actor_id, accion, recurso_tipo, recurso_id, detalle)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		e.EmpresaID, e.ActorID, e.Accion, e.RecursoTipo, e.RecursoID, detalle,
	)
	if err != nil {
		return fmt.Errorf("registrar auditoria: %w", err)
	}
	return nil
}

func (r *AuditoriaRepository) Listar(ctx context.Context, f gestionapp.FiltroAuditoria) ([]gestiondomain.Evento, int, error) {
	where := []string{"a.empresa_id = $1"}
	args := []any{f.EmpresaID}
	agregar := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.Accion != "" {
		agregar("a.accion = $%d", f.Accion)
	}
	if f.ActorID != "" {
		agregar("a.actor_id = $%d", f.ActorID)
	}
	if !f.Desde.IsZero() {
		agregar("a.creado_en >= $%d", f.Desde)
	}
	if !f.Hasta.IsZero() {
		agregar("a.creado_en < $%d", f.Hasta)
	}
	condicion := strings.Join(where, " AND ")

	var total int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM auditoria a WHERE "+condicion, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("contar auditoria: %w", err)
	}

	args = append(args, f.Limit, f.Offset)
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT a.id, a.empresa_id, a.actor_id, a.accion, a.recurso_tipo, a.recurso_id, a.detalle, a.creado_en,
		       COALESCE(u.nombre, ''), COALESCE(u.email, '')
		FROM auditoria a
		LEFT JOIN usuarios u ON u.id = a.actor_id AND u.empresa_id = a.empresa_id
		WHERE %s
		ORDER BY a.id DESC
		LIMIT $%d OFFSET $%d`, condicion, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("listar auditoria: %w", err)
	}
	defer rows.Close()

	eventos := make([]gestiondomain.Evento, 0)
	for rows.Next() {
		var e gestiondomain.Evento
		var detalle []byte
		if err := rows.Scan(&e.ID, &e.EmpresaID, &e.ActorID, &e.Accion, &e.RecursoTipo, &e.RecursoID,
			&detalle, &e.CreadoEn, &e.ActorNombre, &e.ActorEmail); err != nil {
			return nil, 0, fmt.Errorf("leer auditoria: %w", err)
		}
		if err := json.Unmarshal(detalle, &e.Detalle); err != nil {
			return nil, 0, fmt.Errorf("decodificar detalle de auditoria: %w", err)
		}
		eventos = append(eventos, e)
	}
	return eventos, total, rows.Err()
}
