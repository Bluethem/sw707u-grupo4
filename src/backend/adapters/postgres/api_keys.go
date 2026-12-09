package postgres

import (
	"context"
	"encoding/json"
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
	scopes, err := json.Marshal(normalizarScopes(info.Scopes))
	if err != nil {
		return platformauth.APIKeyInfo{}, fmt.Errorf("serializar scopes: %w", err)
	}
	err = r.pool.QueryRow(ctx, `
		INSERT INTO api_keys (id, empresa_id, nombre, key_hash, key_prefix, scopes, rate_limit_per_min, daily_request_limit, activo, creado_por)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING creado_en`,
		info.ID, info.EmpresaID, info.Nombre, keyHash, info.KeyPrefix,
		scopes, info.RateLimitPerMin, info.DailyRequestLimit, info.Activo, info.CreadoPor,
	).Scan(&info.CreadoEn)
	if err != nil {
		return platformauth.APIKeyInfo{}, fmt.Errorf("crear api key: %w", err)
	}
	info.Scopes = normalizarScopes(info.Scopes)
	return info, nil
}

func (r *APIKeysRepository) ObtenerPorHash(ctx context.Context, hash string) (*platformauth.APIKeyInfo, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT k.id, k.empresa_id, k.nombre, k.key_prefix, k.scopes, k.rate_limit_per_min,
		       k.daily_request_limit, k.activo, k.creado_por, COALESCE(u.email, ''),
		       k.webhook_url, k.webhook_events, k.webhook_activo,
		       k.creado_en, k.ultimo_uso_en
		FROM api_keys k
		LEFT JOIN usuarios u ON u.id = k.creado_por
		WHERE k.key_hash = $1`, hash)
	info, err := scanAPIKey(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("obtener api key: %w", err)
	}
	return info, nil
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
		SELECT k.id, k.empresa_id, k.nombre, k.key_prefix, k.scopes, k.rate_limit_per_min,
		       k.daily_request_limit, k.activo, k.creado_por, COALESCE(u.email, ''),
		       k.webhook_url, k.webhook_events, k.webhook_activo,
		       k.creado_en, k.ultimo_uso_en
		FROM api_keys k
		LEFT JOIN usuarios u ON u.id = k.creado_por
		WHERE k.empresa_id = $1
		ORDER BY k.creado_en DESC`, empresaID)
	if err != nil {
		return nil, fmt.Errorf("listar api keys: %w", err)
	}
	defer rows.Close()

	var out []platformauth.APIKeyInfo
	for rows.Next() {
		info, err := scanAPIKey(rows)
		if err != nil {
			return nil, fmt.Errorf("leer api key: %w", err)
		}
		out = append(out, *info)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listar api keys: %w", err)
	}
	return out, nil
}

func (r *APIKeysRepository) Desactivar(ctx context.Context, empresaID, id string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin desactivar api key: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if _, err := tx.Exec(ctx, `
		UPDATE api_keys SET activo = false, webhook_activo = false, webhook_url = ''
		WHERE empresa_id = $1 AND id = $2`, empresaID, id); err != nil {
		return fmt.Errorf("desactivar api key: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE webhook_entregas
		SET estado = 'failed', ultimo_error = 'api key revocada', actualizado_en = now()
		WHERE empresa_id = $1 AND api_key_id = $2 AND estado IN ('pending', 'processing')`,
		empresaID, id); err != nil {
		return fmt.Errorf("cancelar webhooks de api key: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit desactivar api key: %w", err)
	}
	return nil
}

type apiKeyScanner interface {
	Scan(dest ...any) error
}

func scanAPIKey(row apiKeyScanner) (*platformauth.APIKeyInfo, error) {
	var info platformauth.APIKeyInfo
	var rawScopes, rawWebhookEvents []byte
	if err := row.Scan(
		&info.ID, &info.EmpresaID, &info.Nombre, &info.KeyPrefix, &rawScopes,
		&info.RateLimitPerMin, &info.DailyRequestLimit, &info.Activo,
		&info.CreadoPor, &info.CreadoPorEmail,
		&info.WebhookURL, &rawWebhookEvents, &info.WebhookActivo,
		&info.CreadoEn, &info.UltimoUsoEn,
	); err != nil {
		return nil, err
	}
	if len(rawScopes) > 0 {
		if err := json.Unmarshal(rawScopes, &info.Scopes); err != nil {
			return nil, fmt.Errorf("leer scopes api key: %w", err)
		}
	}
	if len(rawWebhookEvents) > 0 {
		if err := json.Unmarshal(rawWebhookEvents, &info.WebhookEvents); err != nil {
			return nil, fmt.Errorf("leer webhook events api key: %w", err)
		}
	}
	info.Scopes = normalizarScopes(info.Scopes)
	info.WebhookEvents = normalizarScopes(info.WebhookEvents)
	return &info, nil
}

func normalizarScopes(scopes []string) []string {
	if scopes == nil {
		return []string{}
	}
	return scopes
}

var _ platformauth.APIKeyStore = (*APIKeysRepository)(nil)
