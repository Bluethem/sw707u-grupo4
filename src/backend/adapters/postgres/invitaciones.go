package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type InvitacionRepository struct {
	pool *pgxpool.Pool
}

func NewInvitacionRepository(pool *pgxpool.Pool) *InvitacionRepository {
	return &InvitacionRepository{pool: pool}
}

func (r *InvitacionRepository) Crear(ctx context.Context, inv notificaciones.Invitacion) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO invitaciones
			(id, empresa_id, usuario_id, email, rol, token_hash, expira_en, creado_por)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		inv.ID, inv.EmpresaID, inv.UsuarioID, inv.Email, inv.Rol,
		inv.TokenHash, inv.ExpiraEn, inv.CreadoPor,
	)
	if err != nil {
		return fmt.Errorf("crear invitacion: %w", err)
	}
	return nil
}

func (r *InvitacionRepository) ObtenerPorHash(ctx context.Context, hash string) (*notificaciones.Invitacion, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT i.id, i.empresa_id, e.razon_social, i.usuario_id, u.nombre,
		       i.email, i.rol, i.token_hash, i.expira_en, i.usado_en,
		       i.creado_por, i.creado_en
		FROM invitaciones i
		JOIN empresas e ON e.id = i.empresa_id
		JOIN usuarios u ON u.id = i.usuario_id
		WHERE i.token_hash = $1`, hash)
	inv, err := scanInvitacion(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("obtener invitacion: %w", err)
	}
	return inv, nil
}

func (r *InvitacionRepository) Aceptar(
	ctx context.Context, hash, passwordHash string, ahora time.Time,
) (*notificaciones.Invitacion, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin aceptar invitacion: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	row := tx.QueryRow(ctx, `
		SELECT i.id, i.empresa_id, e.razon_social, i.usuario_id, u.nombre,
		       i.email, i.rol, i.token_hash, i.expira_en, i.usado_en,
		       i.creado_por, i.creado_en
		FROM invitaciones i
		JOIN empresas e ON e.id = i.empresa_id
		JOIN usuarios u ON u.id = i.usuario_id
		WHERE i.token_hash = $1
		FOR UPDATE OF i`, hash)
	inv, err := scanInvitacion(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notificaciones.ErrInvitacionInvalida
	}
	if err != nil {
		return nil, fmt.Errorf("bloquear invitacion: %w", err)
	}
	if inv.UsadoEn != nil || !inv.ExpiraEn.After(ahora) {
		return nil, notificaciones.ErrInvitacionInvalida
	}
	if _, err := tx.Exec(ctx, `UPDATE usuarios SET password_hash = $2 WHERE id = $1`, inv.UsuarioID, passwordHash); err != nil {
		return nil, fmt.Errorf("actualizar password: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE invitaciones SET usado_en = $2 WHERE id = $1`, inv.ID, ahora); err != nil {
		return nil, fmt.Errorf("marcar invitacion usada: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit invitacion: %w", err)
	}
	inv.UsadoEn = &ahora
	return inv, nil
}

type invitacionScanner interface {
	Scan(dest ...any) error
}

func scanInvitacion(row invitacionScanner) (*notificaciones.Invitacion, error) {
	var inv notificaciones.Invitacion
	if err := row.Scan(
		&inv.ID, &inv.EmpresaID, &inv.EmpresaNombre, &inv.UsuarioID, &inv.Nombre,
		&inv.Email, &inv.Rol, &inv.TokenHash, &inv.ExpiraEn, &inv.UsadoEn,
		&inv.CreadoPor, &inv.CreadoEn,
	); err != nil {
		return nil, err
	}
	return &inv, nil
}

var _ notificaciones.InvitacionRepo = (*InvitacionRepository)(nil)
