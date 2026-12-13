package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Perfil es la foto y las preferencias de interfaz de una persona.
type Perfil struct {
	Avatar       *string         `json:"avatar"`
	Preferencias json.RawMessage `json:"preferencias"`
}

type PerfilesRepository struct {
	pool *pgxpool.Pool
}

func NewPerfilesRepository(pool *pgxpool.Pool) *PerfilesRepository {
	return &PerfilesRepository{pool: pool}
}

// Obtener devuelve el perfil; si no existe, uno vacío.
func (r *PerfilesRepository) Obtener(ctx context.Context, usuarioID string) (Perfil, error) {
	var p Perfil
	var prefs []byte
	err := r.pool.QueryRow(ctx, `SELECT avatar, preferencias FROM perfiles_usuario WHERE usuario_id = $1`, usuarioID).
		Scan(&p.Avatar, &prefs)
	if errors.Is(err, pgx.ErrNoRows) {
		return Perfil{Preferencias: json.RawMessage(`{}`)}, nil
	}
	if err != nil {
		return Perfil{}, fmt.Errorf("obtener perfil: %w", err)
	}
	p.Preferencias = prefs
	return p, nil
}

// Guardar cambia la foto (cambiarAvatar; nil la quita) y/o las preferencias.
func (r *PerfilesRepository) Guardar(ctx context.Context, usuarioID string, cambiarAvatar bool, avatar *string, preferencias json.RawMessage) (Perfil, error) {
	var prefs any
	if preferencias != nil {
		prefs = string(preferencias)
	}
	if _, err := r.pool.Exec(ctx, `
		INSERT INTO perfiles_usuario (usuario_id, avatar, preferencias)
		VALUES ($1, CASE WHEN $2 THEN $3 ELSE NULL END, COALESCE($4::jsonb, '{}'::jsonb))
		ON CONFLICT (usuario_id) DO UPDATE SET
		  avatar = CASE WHEN $2 THEN $3 ELSE perfiles_usuario.avatar END,
		  preferencias = COALESCE($4::jsonb, perfiles_usuario.preferencias),
		  actualizado_en = now()`, usuarioID, cambiarAvatar, avatar, prefs); err != nil {
		return Perfil{}, fmt.Errorf("guardar perfil: %w", err)
	}
	return r.Obtener(ctx, usuarioID)
}
