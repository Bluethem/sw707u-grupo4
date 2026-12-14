package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PasswordVerificacion es un código (cambio) o enlace (recuperación) de
// contraseña pendiente. SecretoHash es el SHA-256 del código o del enlace.
type PasswordVerificacion struct {
	ID                string
	Tipo              string // cambio, recuperacion
	Cuenta            string // usuario, plataforma
	CuentaID          string
	EmpresaID         string
	Email             string
	SecretoHash       string
	PasswordHashNueva string
	Intentos          int
	IP                string
	ExpiraEn          time.Time
	UsadoEn           *time.Time
	CreadoEn          time.Time
}

type PasswordVerificacionRepository struct {
	pool *pgxpool.Pool
}

func NewPasswordVerificacionRepository(pool *pgxpool.Pool) *PasswordVerificacionRepository {
	return &PasswordVerificacionRepository{pool: pool}
}

// Crear guarda la verificación e invalida las anteriores pendientes del mismo
// tipo para la misma cuenta: solo vale el último código o enlace enviado.
func (r *PasswordVerificacionRepository) Crear(ctx context.Context, v PasswordVerificacion) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("crear verificación: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		UPDATE password_verificaciones SET usado_en = now()
		WHERE cuenta_id = $1 AND tipo = $2 AND usado_en IS NULL`, v.CuentaID, v.Tipo); err != nil {
		return fmt.Errorf("invalidar verificaciones: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO password_verificaciones
			(id, tipo, cuenta, cuenta_id, empresa_id, email, secreto_hash, password_hash_nueva, ip, expira_en)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		v.ID, v.Tipo, v.Cuenta, v.CuentaID, v.EmpresaID, v.Email, v.SecretoHash, v.PasswordHashNueva, v.IP, v.ExpiraEn,
	); err != nil {
		return fmt.Errorf("insertar verificación: %w", err)
	}
	return tx.Commit(ctx)
}

const passwordVerifColumnas = `id, tipo, cuenta, cuenta_id, empresa_id, email, secreto_hash,
	password_hash_nueva, intentos, ip, expira_en, usado_en, creado_en`

func scanPasswordVerif(row pgx.Row) (*PasswordVerificacion, error) {
	var v PasswordVerificacion
	err := row.Scan(&v.ID, &v.Tipo, &v.Cuenta, &v.CuentaID, &v.EmpresaID, &v.Email, &v.SecretoHash,
		&v.PasswordHashNueva, &v.Intentos, &v.IP, &v.ExpiraEn, &v.UsadoEn, &v.CreadoEn)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("leer verificación: %w", err)
	}
	return &v, nil
}

// ObtenerPorID devuelve nil si no existe.
func (r *PasswordVerificacionRepository) ObtenerPorID(ctx context.Context, id string) (*PasswordVerificacion, error) {
	return scanPasswordVerif(r.pool.QueryRow(ctx,
		`SELECT `+passwordVerifColumnas+` FROM password_verificaciones WHERE id = $1`, id))
}

// ObtenerPorSecreto busca por el hash del enlace; nil si no existe.
func (r *PasswordVerificacionRepository) ObtenerPorSecreto(ctx context.Context, tipo, secretoHash string) (*PasswordVerificacion, error) {
	return scanPasswordVerif(r.pool.QueryRow(ctx,
		`SELECT `+passwordVerifColumnas+` FROM password_verificaciones WHERE tipo = $1 AND secreto_hash = $2`,
		tipo, secretoHash))
}

// RegistrarIntentoFallido suma un intento y devuelve el total.
func (r *PasswordVerificacionRepository) RegistrarIntentoFallido(ctx context.Context, id string) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `
		UPDATE password_verificaciones SET intentos = intentos + 1 WHERE id = $1 RETURNING intentos`, id).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("registrar intento: %w", err)
	}
	return n, nil
}

// MarcarUsada consume la verificación una sola vez: false si ya estaba usada
// o vencida (dos pedidos simultáneos no pueden usarla ambos).
func (r *PasswordVerificacionRepository) MarcarUsada(ctx context.Context, id string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE password_verificaciones SET usado_en = now()
		WHERE id = $1 AND usado_en IS NULL AND expira_en > now()`, id)
	if err != nil {
		return false, fmt.Errorf("marcar verificación: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// ContarRecientes cuenta las verificaciones creadas desde una fecha para un
// correo (limita los envíos de recuperación) o para una cuenta.
func (r *PasswordVerificacionRepository) ContarRecientes(ctx context.Context, tipo, email, cuentaID string, desde time.Time) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM password_verificaciones
		WHERE tipo = $1 AND creado_en >= $4 AND ((email <> '' AND email = $2) OR (cuenta_id <> '' AND cuenta_id = $3))`,
		tipo, email, cuentaID, desde).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("contar verificaciones: %w", err)
	}
	return n, nil
}
