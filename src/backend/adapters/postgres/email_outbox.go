package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EmailOutboxRepository struct {
	pool *pgxpool.Pool
}

func NewEmailOutboxRepository(pool *pgxpool.Pool) *EmailOutboxRepository {
	return &EmailOutboxRepository{pool: pool}
}

func (r *EmailOutboxRepository) Enqueue(ctx context.Context, msg notificaciones.Mensaje) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO email_outbox
			(id, to_email, subject, html, text, idempotency_key)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (idempotency_key) DO NOTHING`,
		msg.ID, msg.To, msg.Subject, msg.HTML, msg.Text, msg.IdempotencyKey,
	)
	if err != nil {
		return fmt.Errorf("enqueue email: %w", err)
	}
	return nil
}

func (r *EmailOutboxRepository) Claim(ctx context.Context, limit int) ([]notificaciones.Mensaje, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := r.pool.Query(ctx, `
		WITH lote AS (
			SELECT id FROM email_outbox
			WHERE estado = 'pending' AND disponible_en <= now()
			ORDER BY creado_en
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE email_outbox e
		SET estado = 'processing',
		    intentos = e.intentos + 1,
		    actualizado_en = now()
		FROM lote
		WHERE e.id = lote.id
		RETURNING e.id, e.to_email, e.subject, e.html, e.text, e.idempotency_key, e.intentos`, limit)
	if err != nil {
		return nil, fmt.Errorf("claim emails: %w", err)
	}
	defer rows.Close()

	out := make([]notificaciones.Mensaje, 0)
	for rows.Next() {
		var msg notificaciones.Mensaje
		if err := rows.Scan(
			&msg.ID, &msg.To, &msg.Subject, &msg.HTML, &msg.Text,
			&msg.IdempotencyKey, &msg.Intentos,
		); err != nil {
			return nil, fmt.Errorf("leer email: %w", err)
		}
		out = append(out, msg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("claim emails: %w", err)
	}
	return out, nil
}

func (r *EmailOutboxRepository) MarkDone(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE email_outbox
		SET estado = 'done', ultimo_error = '', actualizado_en = now()
		WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("marcar email done: %w", err)
	}
	return nil
}

func (r *EmailOutboxRepository) MarkRetry(ctx context.Context, id, errMsg string, next time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE email_outbox
		SET estado = 'pending', ultimo_error = $2, disponible_en = $3, actualizado_en = now()
		WHERE id = $1`, id, errMsg, next)
	if err != nil {
		return fmt.Errorf("reprogramar email: %w", err)
	}
	return nil
}

func (r *EmailOutboxRepository) MarkFailed(ctx context.Context, id, errMsg string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE email_outbox
		SET estado = 'failed', ultimo_error = $2, actualizado_en = now()
		WHERE id = $1`, id, errMsg)
	if err != nil {
		return fmt.Errorf("marcar email failed: %w", err)
	}
	return nil
}

var _ notificaciones.Outbox = (*EmailOutboxRepository)(nil)
