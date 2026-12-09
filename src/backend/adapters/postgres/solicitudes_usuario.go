package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SolicitudUsuarioRepository struct {
	pool *pgxpool.Pool
}

func NewSolicitudUsuarioRepository(pool *pgxpool.Pool) *SolicitudUsuarioRepository {
	return &SolicitudUsuarioRepository{pool: pool}
}

func (r *SolicitudUsuarioRepository) Crear(ctx context.Context, s plataformadomain.SolicitudUsuario) (plataformadomain.SolicitudUsuario, error) {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO solicitudes_usuario (id, empresa_id, nombre, email, estado)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING creado_en`,
		s.ID, s.EmpresaID, s.Nombre, s.Email, s.Estado,
	).Scan(&s.CreadoEn)
	if err != nil {
		return plataformadomain.SolicitudUsuario{}, mapGestionError("crear solicitud de desarrollador", err)
	}
	return s, nil
}

func (r *SolicitudUsuarioRepository) Listar(
	ctx context.Context, empresaID string, estado plataformadomain.EstadoSolicitudUsuario,
) ([]plataformadomain.SolicitudUsuario, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT s.id, s.empresa_id, e.razon_social, e.ruc, s.nombre, s.email,
		       s.estado, s.motivo_rechazo, s.revisado_por, s.revisado_en, s.creado_en
		FROM solicitudes_usuario s
		JOIN empresas e ON e.id = s.empresa_id
		WHERE s.empresa_id = $1 AND ($2 = '' OR s.estado = $2)
		ORDER BY s.creado_en DESC`, empresaID, string(estado))
	if err != nil {
		return nil, fmt.Errorf("listar solicitudes de desarrollador: %w", err)
	}
	defer rows.Close()
	out := make([]plataformadomain.SolicitudUsuario, 0)
	for rows.Next() {
		s, err := scanSolicitudUsuario(rows)
		if err != nil {
			return nil, fmt.Errorf("leer solicitud de desarrollador: %w", err)
		}
		out = append(out, *s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listar solicitudes de desarrollador: %w", err)
	}
	return out, nil
}

func (r *SolicitudUsuarioRepository) Obtener(
	ctx context.Context, empresaID, id string,
) (plataformadomain.SolicitudUsuario, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT s.id, s.empresa_id, e.razon_social, e.ruc, s.nombre, s.email,
		       s.estado, s.motivo_rechazo, s.revisado_por, s.revisado_en, s.creado_en
		FROM solicitudes_usuario s
		JOIN empresas e ON e.id = s.empresa_id
		WHERE s.id = $1 AND s.empresa_id = $2`, id, empresaID)
	s, err := scanSolicitudUsuario(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return plataformadomain.SolicitudUsuario{}, plataformadomain.ErrSolicitudUsuarioNoEncontrada
	}
	if err != nil {
		return plataformadomain.SolicitudUsuario{}, fmt.Errorf("obtener solicitud de desarrollador: %w", err)
	}
	return *s, nil
}

func (r *SolicitudUsuarioRepository) Aprobar(
	ctx context.Context, p plataformadomain.AprobarSolicitudUsuarioParams,
) (gestiondomain.Usuario, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return gestiondomain.Usuario{}, fmt.Errorf("begin aprobar solicitud desarrollador: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var estado plataformadomain.EstadoSolicitudUsuario
	err = tx.QueryRow(ctx, `
		SELECT estado FROM solicitudes_usuario
		WHERE id = $1 AND empresa_id = $2 FOR UPDATE`, p.SolicitudID, p.EmpresaID).Scan(&estado)
	if errors.Is(err, pgx.ErrNoRows) {
		return gestiondomain.Usuario{}, plataformadomain.ErrSolicitudUsuarioNoEncontrada
	}
	if err != nil {
		return gestiondomain.Usuario{}, fmt.Errorf("bloquear solicitud desarrollador: %w", err)
	}
	if estado != plataformadomain.SolicitudUsuarioPendiente {
		return gestiondomain.Usuario{}, plataformadomain.ErrSolicitudUsuarioRevisada
	}

	usuario := gestiondomain.Usuario{
		ID: p.UsuarioID, EmpresaID: p.EmpresaID, Email: p.Email,
		PasswordHash: p.PasswordHash, Nombre: p.Nombre,
		Rol: gestiondomain.RolDesarrollador, Activo: true,
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO usuarios (id, empresa_id, email, password_hash, nombre, rol, activo)
		VALUES ($1, $2, $3, $4, $5, 'desarrollador', true)
		RETURNING creado_en`,
		usuario.ID, usuario.EmpresaID, usuario.Email, usuario.PasswordHash, usuario.Nombre,
	).Scan(&usuario.CreadoEn)
	if err != nil {
		return gestiondomain.Usuario{}, mapGestionError("crear desarrollador", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE solicitudes_usuario
		SET estado = 'aprobada', revisado_por = $2, revisado_en = $3
		WHERE id = $1`, p.SolicitudID, p.RevisadoPor, p.Ahora); err != nil {
		return gestiondomain.Usuario{}, fmt.Errorf("aprobar solicitud desarrollador: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return gestiondomain.Usuario{}, fmt.Errorf("commit solicitud desarrollador: %w", err)
	}
	return usuario, nil
}

func (r *SolicitudUsuarioRepository) Rechazar(
	ctx context.Context, empresaID, id, revisadoPor, motivo string, ahora time.Time,
) (plataformadomain.SolicitudUsuario, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return plataformadomain.SolicitudUsuario{}, fmt.Errorf("begin rechazar solicitud desarrollador: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	row := tx.QueryRow(ctx, `
		SELECT s.id, s.empresa_id, e.razon_social, e.ruc, s.nombre, s.email,
		       s.estado, s.motivo_rechazo, s.revisado_por, s.revisado_en, s.creado_en
		FROM solicitudes_usuario s
		JOIN empresas e ON e.id = s.empresa_id
		WHERE s.id = $1 AND s.empresa_id = $2 FOR UPDATE OF s`, id, empresaID)
	s, err := scanSolicitudUsuario(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return plataformadomain.SolicitudUsuario{}, plataformadomain.ErrSolicitudUsuarioNoEncontrada
	}
	if err != nil {
		return plataformadomain.SolicitudUsuario{}, fmt.Errorf("bloquear solicitud desarrollador: %w", err)
	}
	if s.Estado != plataformadomain.SolicitudUsuarioPendiente {
		return plataformadomain.SolicitudUsuario{}, plataformadomain.ErrSolicitudUsuarioRevisada
	}
	if _, err := tx.Exec(ctx, `
		UPDATE solicitudes_usuario
		SET estado = 'rechazada', motivo_rechazo = $2, revisado_por = $3, revisado_en = $4
		WHERE id = $1`, id, motivo, revisadoPor, ahora); err != nil {
		return plataformadomain.SolicitudUsuario{}, fmt.Errorf("rechazar solicitud desarrollador: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return plataformadomain.SolicitudUsuario{}, fmt.Errorf("commit rechazo desarrollador: %w", err)
	}
	s.Estado = plataformadomain.SolicitudUsuarioRechazada
	s.MotivoRechazo = motivo
	s.RevisadoPor = &revisadoPor
	s.RevisadoEn = &ahora
	return *s, nil
}

type solicitudUsuarioScanner interface {
	Scan(dest ...any) error
}

func scanSolicitudUsuario(row solicitudUsuarioScanner) (*plataformadomain.SolicitudUsuario, error) {
	var s plataformadomain.SolicitudUsuario
	if err := row.Scan(
		&s.ID, &s.EmpresaID, &s.EmpresaNombre, &s.EmpresaRUC, &s.Nombre, &s.Email,
		&s.Estado, &s.MotivoRechazo, &s.RevisadoPor, &s.RevisadoEn, &s.CreadoEn,
	); err != nil {
		return nil, err
	}
	return &s, nil
}
