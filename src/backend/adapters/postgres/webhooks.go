package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/webhooks"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type WebhookRepository struct {
	pool *pgxpool.Pool
}

func NewWebhookRepository(pool *pgxpool.Pool) *WebhookRepository {
	return &WebhookRepository{pool: pool}
}

func (r *WebhookRepository) Destinos(ctx context.Context, empresaID, evento string) ([]webhooks.Destino, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, empresa_id, webhook_url, webhook_secret
		FROM api_keys
		WHERE empresa_id = $1 AND activo
		  AND webhook_activo AND webhook_url <> ''
		  AND webhook_events ? $2`, empresaID, evento)
	if err != nil {
		return nil, fmt.Errorf("destinos webhook: %w", err)
	}
	defer rows.Close()
	out := make([]webhooks.Destino, 0)
	for rows.Next() {
		var d webhooks.Destino
		if err := rows.Scan(&d.APIKeyID, &d.EmpresaID, &d.URL, &d.Secret); err != nil {
			return nil, fmt.Errorf("leer destino webhook: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("destinos webhook: %w", err)
	}
	return out, nil
}

func (r *WebhookRepository) Enqueue(ctx context.Context, e webhooks.Entrega) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO webhook_entregas
			(id, api_key_id, empresa_id, evento, comprobante_id, url, secret, payload)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8)`,
		e.ID, e.APIKeyID, e.EmpresaID, e.Evento, e.ComprobanteID, e.URL, e.Secret, e.Payload,
	)
	if err != nil {
		return fmt.Errorf("encolar webhook: %w", err)
	}
	return nil
}

func (r *WebhookRepository) Claim(ctx context.Context, limit int) ([]webhooks.Entrega, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := r.pool.Query(ctx, `
		WITH lote AS (
			SELECT w.id FROM webhook_entregas w
			WHERE w.estado = 'pending' AND w.disponible_en <= now()
			  AND EXISTS (SELECT 1 FROM api_keys k WHERE k.id = w.api_key_id AND k.activo)
			ORDER BY w.creado_en
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE webhook_entregas w
		SET estado = 'processing', intentos = w.intentos + 1, actualizado_en = now()
		FROM lote
		WHERE w.id = lote.id
		RETURNING w.id, w.api_key_id, w.empresa_id, w.evento, COALESCE(w.comprobante_id, ''),
		          w.url, w.secret, w.payload, w.intentos`, limit)
	if err != nil {
		return nil, fmt.Errorf("claim webhooks: %w", err)
	}
	defer rows.Close()
	out := make([]webhooks.Entrega, 0)
	for rows.Next() {
		var e webhooks.Entrega
		if err := rows.Scan(
			&e.ID, &e.APIKeyID, &e.EmpresaID, &e.Evento, &e.ComprobanteID,
			&e.URL, &e.Secret, &e.Payload, &e.Intentos,
		); err != nil {
			return nil, fmt.Errorf("leer webhook: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("claim webhooks: %w", err)
	}
	return out, nil
}

func (r *WebhookRepository) MarkDone(ctx context.Context, id string, status int) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE webhook_entregas
		SET estado = 'done', respuesta_status = $2, ultimo_error = '', actualizado_en = now()
		WHERE id = $1`, id, status)
	if err != nil {
		return fmt.Errorf("marcar webhook done: %w", err)
	}
	return nil
}

func (r *WebhookRepository) MarkRetry(ctx context.Context, id string, status int, errMsg string, next time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE webhook_entregas
		SET estado = 'pending', respuesta_status = $2, ultimo_error = $3,
		    disponible_en = $4, actualizado_en = now()
		WHERE id = $1`, id, status, errMsg, next)
	if err != nil {
		return fmt.Errorf("reprogramar webhook: %w", err)
	}
	return nil
}

func (r *WebhookRepository) MarkFailed(ctx context.Context, id string, status int, errMsg string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE webhook_entregas
		SET estado = 'failed', respuesta_status = $2, ultimo_error = $3, actualizado_en = now()
		WHERE id = $1`, id, status, errMsg)
	if err != nil {
		return fmt.Errorf("marcar webhook failed: %w", err)
	}
	return nil
}

func (r *WebhookRepository) ListarEntregas(
	ctx context.Context, empresaID, apiKeyID string, limit int,
) ([]webhooks.EntregaResumen, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, api_key_id, evento, COALESCE(comprobante_id, ''), estado,
		       intentos, respuesta_status, ultimo_error, creado_en, actualizado_en
		FROM webhook_entregas
		WHERE empresa_id = $1 AND api_key_id = $2
		ORDER BY creado_en DESC
		LIMIT $3`, empresaID, apiKeyID, limit)
	if err != nil {
		return nil, fmt.Errorf("listar entregas webhook: %w", err)
	}
	defer rows.Close()
	out := make([]webhooks.EntregaResumen, 0)
	for rows.Next() {
		var e webhooks.EntregaResumen
		if err := rows.Scan(
			&e.ID, &e.APIKeyID, &e.Evento, &e.ComprobanteID, &e.Estado,
			&e.Intentos, &e.RespuestaStatus, &e.UltimoError, &e.CreadoEn, &e.ActualizadoEn,
		); err != nil {
			return nil, fmt.Errorf("leer entrega webhook: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listar entregas webhook: %w", err)
	}
	return out, nil
}

func (r *WebhookRepository) Configurar(
	ctx context.Context, empresaID, apiKeyID, url string, events []string, activo bool, secret string,
) (string, error) {
	eventsJSON, err := json.Marshal(events)
	if err != nil {
		return "", fmt.Errorf("serializar webhook events: %w", err)
	}
	var result string
	err = r.pool.QueryRow(ctx, `
		UPDATE api_keys
		SET webhook_url = $3, webhook_events = $4, webhook_activo = $5,
		    webhook_secret = CASE WHEN $6 <> '' THEN $6 ELSE webhook_secret END
		WHERE id = $2 AND empresa_id = $1 AND activo
		RETURNING webhook_secret`,
		empresaID, apiKeyID, url, eventsJSON, activo, secret,
	).Scan(&result)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", webhooks.ErrAPIKeyInactiva
	}
	if err != nil {
		return "", fmt.Errorf("configurar webhook: %w", err)
	}
	return result, nil
}

func (r *WebhookRepository) ObtenerConfig(ctx context.Context, empresaID, apiKeyID string) (*webhooks.Config, error) {
	var cfg webhooks.Config
	var raw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT webhook_url, webhook_events, webhook_activo
		FROM api_keys WHERE id = $2 AND empresa_id = $1`,
		empresaID, apiKeyID,
	).Scan(&cfg.URL, &raw, &cfg.Activo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("obtener webhook: %w", err)
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &cfg.Events); err != nil {
			return nil, fmt.Errorf("leer webhook events: %w", err)
		}
	}
	if cfg.Events == nil {
		cfg.Events = []string{}
	}
	return &cfg, nil
}

func (r *WebhookRepository) EliminarConfig(ctx context.Context, empresaID, apiKeyID string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE api_keys
		SET webhook_url = '', webhook_events = '[]'::jsonb, webhook_activo = false, webhook_secret = ''
		WHERE id = $2 AND empresa_id = $1`, empresaID, apiKeyID)
	if err != nil {
		return fmt.Errorf("eliminar webhook: %w", err)
	}
	return nil
}

func (r *WebhookRepository) ObtenerSecreto(ctx context.Context, empresaID, apiKeyID string) (string, error) {
	var secret string
	var activo bool
	err := r.pool.QueryRow(ctx, `
		SELECT webhook_secret, activo FROM api_keys WHERE id = $2 AND empresa_id = $1`,
		empresaID, apiKeyID).Scan(&secret, &activo)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("api key no encontrada")
	}
	if err != nil {
		return "", fmt.Errorf("obtener secreto webhook: %w", err)
	}
	if !activo {
		return "", webhooks.ErrAPIKeyInactiva
	}
	return secret, nil
}
