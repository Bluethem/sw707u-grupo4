package postgres

import (
	"context"
	"errors"
	"fmt"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PlataformaRepository struct {
	pool *pgxpool.Pool
}

func NewPlataformaRepository(pool *pgxpool.Pool) *PlataformaRepository {
	return &PlataformaRepository{pool: pool}
}

func (r *PlataformaRepository) ListarEmpresas(ctx context.Context) ([]plataformadomain.EmpresaResumen, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT e.id, e.ruc, e.razon_social, e.activa, e.creado_en,
		       (SELECT count(*) FROM usuarios u WHERE u.empresa_id = e.id) AS usuarios,
		       (SELECT count(*) FROM comprobantes c WHERE c.empresa_id = e.id) AS comprobantes,
		       e.max_cajeros,
		       (SELECT count(*) FROM usuarios u WHERE u.empresa_id = e.id AND u.rol = 'cajero' AND u.activo)
		FROM empresas e
		ORDER BY e.creado_en DESC`)
	if err != nil {
		return nil, fmt.Errorf("listar empresas: %w", err)
	}
	defer rows.Close()
	out := make([]plataformadomain.EmpresaResumen, 0)
	for rows.Next() {
		var e plataformadomain.EmpresaResumen
		if err := rows.Scan(&e.ID, &e.RUC, &e.RazonSocial, &e.Activa, &e.CreadoEn, &e.Usuarios, &e.Comprobantes,
			&e.MaxCajeros, &e.CajerosActivos); err != nil {
			return nil, fmt.Errorf("leer empresa: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listar empresas: %w", err)
	}
	return out, nil
}

func (r *PlataformaRepository) ActualizarEmpresaActiva(ctx context.Context, id string, activa bool) error {
	if _, err := r.pool.Exec(ctx, `UPDATE empresas SET activa = $2 WHERE id = $1`, id, activa); err != nil {
		return fmt.Errorf("actualizar empresa: %w", err)
	}
	return nil
}

func (r *PlataformaRepository) ListarUsuarios(
	ctx context.Context, empresaID, q string,
) ([]plataformadomain.UsuarioResumen, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.id, u.empresa_id, e.razon_social, e.ruc, u.email, u.nombre,
		       u.rol, u.activo, u.creado_en
		FROM usuarios u
		JOIN empresas e ON e.id = u.empresa_id
		WHERE ($1 = '' OR u.empresa_id = $1)
		  AND ($2 = '' OR u.email ILIKE '%' || $2 || '%' OR u.nombre ILIKE '%' || $2 || '%')
		ORDER BY e.razon_social, u.creado_en
		LIMIT 500`, empresaID, q)
	if err != nil {
		return nil, fmt.Errorf("listar usuarios de plataforma: %w", err)
	}
	defer rows.Close()
	out := make([]plataformadomain.UsuarioResumen, 0)
	for rows.Next() {
		var u plataformadomain.UsuarioResumen
		if err := rows.Scan(
			&u.ID, &u.EmpresaID, &u.EmpresaNombre, &u.EmpresaRUC,
			&u.Email, &u.Nombre, &u.Rol, &u.Activo, &u.CreadoEn,
		); err != nil {
			return nil, fmt.Errorf("leer usuario de plataforma: %w", err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listar usuarios de plataforma: %w", err)
	}
	return out, nil
}

func (r *PlataformaRepository) ObtenerUsuarioPorID(ctx context.Context, id string) (gestiondomain.Usuario, error) {
	var u gestiondomain.Usuario
	err := r.pool.QueryRow(ctx, `
		SELECT id, empresa_id, email, password_hash, nombre, rol, activo, creado_en
		FROM usuarios WHERE id = $1`, id).Scan(
		&u.ID, &u.EmpresaID, &u.Email, &u.PasswordHash,
		&u.Nombre, &u.Rol, &u.Activo, &u.CreadoEn,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return gestiondomain.Usuario{}, gestiondomain.ErrNoEncontrado
	}
	if err != nil {
		return gestiondomain.Usuario{}, fmt.Errorf("obtener usuario de plataforma: %w", err)
	}
	return u, nil
}

func (r *PlataformaRepository) ActualizarUsuarioActivo(ctx context.Context, id string, activo bool) error {
	if _, err := r.pool.Exec(ctx, `UPDATE usuarios SET activo = $2 WHERE id = $1`, id, activo); err != nil {
		return fmt.Errorf("actualizar usuario: %w", err)
	}
	return nil
}

func (r *PlataformaRepository) ActualizarPasswordHash(ctx context.Context, id, hash string) error {
	if _, err := r.pool.Exec(ctx, `UPDATE usuarios SET password_hash = $2 WHERE id = $1`, id, hash); err != nil {
		return fmt.Errorf("actualizar password de usuario: %w", err)
	}
	return nil
}
