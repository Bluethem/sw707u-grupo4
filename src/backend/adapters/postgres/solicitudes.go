package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SolicitudRepository struct {
	pool *pgxpool.Pool
}

func NewSolicitudRepository(pool *pgxpool.Pool) *SolicitudRepository {
	return &SolicitudRepository{pool: pool}
}

func (r *SolicitudRepository) Crear(ctx context.Context, s plataformadomain.Solicitud) (plataformadomain.Solicitud, error) {
	var verificacion []byte
	if s.RUCVerificacion != nil {
		raw, err := json.Marshal(s.RUCVerificacion)
		if err != nil {
			return plataformadomain.Solicitud{}, fmt.Errorf("serializar verificacion ruc: %w", err)
		}
		verificacion = raw
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return plataformadomain.Solicitud{}, fmt.Errorf("begin crear solicitud: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// Una solicitud que nunca confirmó su correo y cuyo enlace venció no debe
	// bloquear para siempre ese RUC o ese correo (índices de pendientes).
	if _, err := tx.Exec(ctx, `
		DELETE FROM solicitudes_acceso
		WHERE estado = 'pendiente'
		  AND email_verificado_en IS NULL
		  AND verificacion_expira_en < now()
		  AND (ruc = $1 OR admin_email = $2)`, s.RUC, s.AdminEmail); err != nil {
		return plataformadomain.Solicitud{}, fmt.Errorf("limpiar solicitudes vencidas: %w", err)
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO solicitudes_acceso
			(id, ruc, razon_social, admin_nombre, admin_email, estado,
			 verificacion_token_hash, verificacion_expira_en,
			 consentimiento_en, politica_version, ruc_verificacion, regimen)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING creado_en`,
		s.ID, s.RUC, s.RazonSocial, s.AdminNombre, s.AdminEmail, s.Estado,
		nullIfEmpty(s.TokenHash), nullTime(s.TokenExpira),
		s.ConsentimientoEn, s.PoliticaVersion, verificacion, s.Regimen,
	).Scan(&s.CreadoEn)
	if err != nil {
		return plataformadomain.Solicitud{}, mapGestionError("crear solicitud", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return plataformadomain.Solicitud{}, fmt.Errorf("commit crear solicitud: %w", err)
	}
	return s, nil
}

func (r *SolicitudRepository) VerificarCorreo(
	ctx context.Context, tokenHash string, ahora time.Time,
) (plataformadomain.Solicitud, error) {
	s, err := scanSolicitud(r.pool.QueryRow(ctx, `
		UPDATE solicitudes_acceso
		SET email_verificado_en = $2, verificacion_token_hash = NULL
		WHERE verificacion_token_hash = $1
		  AND estado = 'pendiente'
		  AND email_verificado_en IS NULL
		  AND verificacion_expira_en > $2
		RETURNING `+solicitudColumnas, tokenHash, ahora))
	if errors.Is(err, pgx.ErrNoRows) {
		return plataformadomain.Solicitud{}, plataformadomain.ErrTokenVerificacion
	}
	if err != nil {
		return plataformadomain.Solicitud{}, fmt.Errorf("verificar correo: %w", err)
	}
	return *s, nil
}

// GuardarVerificacionRUC reemplaza la verificación del RUC de una solicitud pendiente.
func (r *SolicitudRepository) GuardarVerificacionRUC(
	ctx context.Context, id string, v plataformadomain.VerificacionRUC,
) (plataformadomain.Solicitud, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return plataformadomain.Solicitud{}, err
	}
	s, err := scanSolicitud(r.pool.QueryRow(ctx, `
		UPDATE solicitudes_acceso SET ruc_verificacion = $2
		WHERE id = $1 AND estado = 'pendiente'
		RETURNING `+solicitudColumnas, id, raw))
	if errors.Is(err, pgx.ErrNoRows) {
		if _, errObt := r.Obtener(ctx, id); errObt != nil {
			return plataformadomain.Solicitud{}, errObt
		}
		return plataformadomain.Solicitud{}, plataformadomain.ErrYaRevisada
	}
	if err != nil {
		return plataformadomain.Solicitud{}, fmt.Errorf("guardar verificacion ruc: %w", err)
	}
	return *s, nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func (r *SolicitudRepository) Listar(ctx context.Context, estado plataformadomain.EstadoSolicitud) ([]plataformadomain.Solicitud, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+solicitudColumnas+`
		FROM solicitudes_acceso
		WHERE ($1 = '' OR estado = $1)
		ORDER BY creado_en DESC`, string(estado))
	if err != nil {
		return nil, fmt.Errorf("listar solicitudes: %w", err)
	}
	defer rows.Close()

	out := make([]plataformadomain.Solicitud, 0)
	for rows.Next() {
		s, err := scanSolicitud(rows)
		if err != nil {
			return nil, fmt.Errorf("leer solicitud: %w", err)
		}
		out = append(out, *s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listar solicitudes: %w", err)
	}
	return out, nil
}

func (r *SolicitudRepository) Obtener(ctx context.Context, id string) (plataformadomain.Solicitud, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT `+solicitudColumnas+`
		FROM solicitudes_acceso WHERE id = $1`, id)
	s, err := scanSolicitud(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return plataformadomain.Solicitud{}, plataformadomain.ErrNoEncontrada
	}
	if err != nil {
		return plataformadomain.Solicitud{}, fmt.Errorf("obtener solicitud: %w", err)
	}
	return *s, nil
}

func (r *SolicitudRepository) Rechazar(
	ctx context.Context, id, revisadoPor, motivo string, ahora time.Time,
) (plataformadomain.Solicitud, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return plataformadomain.Solicitud{}, fmt.Errorf("begin rechazo: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var s *plataformadomain.Solicitud
	s, err = scanSolicitud(tx.QueryRow(ctx, `
		SELECT `+solicitudColumnas+`
		FROM solicitudes_acceso WHERE id = $1 FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return plataformadomain.Solicitud{}, plataformadomain.ErrNoEncontrada
	}
	if err != nil {
		return plataformadomain.Solicitud{}, fmt.Errorf("bloquear solicitud: %w", err)
	}
	if s.Estado != plataformadomain.SolicitudPendiente {
		return plataformadomain.Solicitud{}, plataformadomain.ErrYaRevisada
	}
	if _, err := tx.Exec(ctx, `
		UPDATE solicitudes_acceso
		SET estado = 'rechazada', motivo_rechazo = $2, revisado_por = $3, revisado_en = $4
		WHERE id = $1`, id, motivo, revisadoPor, ahora); err != nil {
		return plataformadomain.Solicitud{}, fmt.Errorf("rechazar solicitud: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return plataformadomain.Solicitud{}, fmt.Errorf("commit rechazo: %w", err)
	}
	s.Estado = plataformadomain.SolicitudRechazada
	s.MotivoRechazo = motivo
	s.RevisadoPor = &revisadoPor
	s.RevisadoEn = &ahora
	return *s, nil
}

// Provisionar crea empresa, admin, series y API key en una sola transacción, y
// marca la solicitud como aprobada. Si algo falla no queda un tenant a medias.
func (r *SolicitudRepository) Provisionar(ctx context.Context, p plataformadomain.ProvisionarParams) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin provision: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var estado plataformadomain.EstadoSolicitud
	err = tx.QueryRow(ctx, `SELECT estado FROM solicitudes_acceso WHERE id = $1 FOR UPDATE`, p.SolicitudID).Scan(&estado)
	if errors.Is(err, pgx.ErrNoRows) {
		return plataformadomain.ErrNoEncontrada
	}
	if err != nil {
		return fmt.Errorf("bloquear solicitud: %w", err)
	}
	if estado != plataformadomain.SolicitudPendiente {
		return plataformadomain.ErrYaRevisada
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO empresas (id, ruc, razon_social, domicilio_fiscal, regimen, activa)
		VALUES ($1, $2, $3, $4, $5, true)`,
		p.EmpresaID, p.RUC, p.RazonSocial, p.DomicilioFiscal, p.Regimen,
	); err != nil {
		return mapGestionError("provisionar empresa", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO usuarios (id, empresa_id, email, password_hash, nombre, rol, activo)
		VALUES ($1, $2, $3, $4, $5, 'administrador', true)`,
		p.AdminID, p.EmpresaID, p.AdminEmail, p.AdminPasswordHash, p.AdminNombre,
	); err != nil {
		return mapGestionError("provisionar administrador", err)
	}

	for _, serie := range []struct{ tipo, codigo string }{
		{"boleta", "B001"},
		{"factura", "F001"},
		{"nota_credito", "FC01"},
		{"nota_credito", "BC01"},
	} {
		if _, err := tx.Exec(ctx, `
			INSERT INTO series_correlativos (empresa_id, tipo, serie, siguiente, activa)
			VALUES ($1, $2, $3, 1, true)`,
			p.EmpresaID, serie.tipo, serie.codigo,
		); err != nil {
			return mapGestionError("provisionar series", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE solicitudes_acceso
		SET estado = 'aprobada', motivo_rechazo = '', revisado_por = $2, revisado_en = $3
		WHERE id = $1`, p.SolicitudID, p.RevisadoPor, p.Ahora); err != nil {
		return fmt.Errorf("aprobar solicitud: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit provision: %w", err)
	}
	return nil
}

type solicitudScanner interface {
	Scan(dest ...any) error
}

const solicitudColumnas = `id, ruc, razon_social, admin_nombre, admin_email, estado,
		       motivo_rechazo, revisado_por, revisado_en, creado_en,
		       email_verificado_en, consentimiento_en, politica_version, ruc_verificacion, regimen`

func scanSolicitud(row solicitudScanner) (*plataformadomain.Solicitud, error) {
	var s plataformadomain.Solicitud
	var verificacion []byte
	if err := row.Scan(
		&s.ID, &s.RUC, &s.RazonSocial, &s.AdminNombre, &s.AdminEmail, &s.Estado,
		&s.MotivoRechazo, &s.RevisadoPor, &s.RevisadoEn, &s.CreadoEn,
		&s.EmailVerificadoEn, &s.ConsentimientoEn, &s.PoliticaVersion, &verificacion, &s.Regimen,
	); err != nil {
		return nil, err
	}
	if len(verificacion) > 0 {
		var v plataformadomain.VerificacionRUC
		if err := json.Unmarshal(verificacion, &v); err == nil {
			s.RUCVerificacion = &v
		}
	}
	return &s, nil
}
