package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type ConfigCatalogoRepository struct {
	pool *pgxpool.Pool
}

func NewConfigCatalogoRepository(pool *pgxpool.Pool) *ConfigCatalogoRepository {
	return &ConfigCatalogoRepository{pool: pool}
}

// GetByEmpresaID retorna la configuración de la empresa.
// Si no existe fila en BD devuelve el default del dominio (nunca error por ausencia).
func (r *ConfigCatalogoRepository) GetByEmpresaID(ctx context.Context, empresaID string) (domain.ConfigCatalogo, error) {
	const q = `
		SELECT empresa_id,
		       precio_minimo, precio_maximo,
		       carga_max_filas, carga_max_mb,
		       unidades_permitidas, afectaciones_permitidas,
		       actualizado_en
		FROM config_catalogo
		WHERE empresa_id = $1`

	row := r.pool.QueryRow(ctx, q, empresaID)
	c, err := scanConfigCatalogo(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return r.porDefecto(ctx, empresaID)
	}
	if err != nil {
		return c, err
	}
	// Lo que la plataforma deshabilita deja de valer para la empresa, aunque
	// siga en su configuración guardada.
	lim, err := r.Limites(ctx)
	if err != nil {
		return c, err
	}
	c.UnidadesPermitidas = interseccion(c.UnidadesPermitidas, lim.Unidades)
	c.AfectacionesPermitidas = interseccion(c.AfectacionesPermitidas, lim.Afectaciones)
	return c, nil
}

// porDefecto arma la configuración de una empresa sin fila con los
// parámetros de plataforma y todo lo habilitado en los catálogos.
func (r *ConfigCatalogoRepository) porDefecto(ctx context.Context, empresaID string) (domain.ConfigCatalogo, error) {
	c := domain.DefaultConfigCatalogo(empresaID)
	lim, err := r.Limites(ctx)
	if err != nil {
		return c, err
	}
	c.UnidadesPermitidas = append([]string{}, lim.Unidades...)
	c.AfectacionesPermitidas = append([]string{}, lim.Afectaciones...)
	c.CargaMaxFilas = min(parametroEntero(ctx, r.pool, "catalogo.carga_max_filas_default", c.CargaMaxFilas), lim.MaxFilas)
	c.CargaMaxMB = min(parametroEntero(ctx, r.pool, "catalogo.carga_max_mb_default", c.CargaMaxMB), lim.MaxMB)
	var precio string
	if err := r.pool.QueryRow(ctx, `SELECT valor FROM parametros_plataforma WHERE clave = 'catalogo.precio_minimo_default'`).Scan(&precio); err == nil {
		if d, err := decimal.NewFromString(precio); err == nil && d.GreaterThan(decimal.Zero) {
			c.PrecioMinimo = d
		}
	}
	return c, nil
}

// Limites devuelve lo habilitado por la plataforma. Sin catálogos en la base
// (instalación antigua) usa los valores por defecto del dominio.
func (r *ConfigCatalogoRepository) Limites(ctx context.Context) (domain.LimitesCatalogo, error) {
	lim := domain.DefaultLimites()
	rows, err := r.pool.Query(ctx, `
		SELECT catalogo, COALESCE(valor, codigo) FROM catalogo_sunat
		WHERE habilitado AND soportado ORDER BY catalogo, orden, codigo`)
	if err != nil {
		return lim, fmt.Errorf("límites del catálogo: %w", err)
	}
	var unidades, afectaciones []string
	for rows.Next() {
		var cat, v string
		if err := rows.Scan(&cat, &v); err != nil {
			rows.Close()
			return lim, err
		}
		if cat == CatalogoUnidades {
			unidades = append(unidades, v)
		} else {
			afectaciones = append(afectaciones, v)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return lim, err
	}
	if unidades != nil {
		lim.Unidades = unidades
	}
	if afectaciones != nil {
		lim.Afectaciones = afectaciones
	}
	lim.MaxFilas = parametroEntero(ctx, r.pool, "catalogo.carga_max_filas_tope", lim.MaxFilas)
	lim.MaxMB = parametroEntero(ctx, r.pool, "catalogo.carga_max_mb_tope", lim.MaxMB)
	return lim, nil
}

func interseccion(a, permitidos []string) []string {
	out := make([]string, 0, len(a))
	for _, v := range a {
		for _, p := range permitidos {
			if v == p {
				out = append(out, v)
				break
			}
		}
	}
	return out
}

// Upsert crea o actualiza la configuración de la empresa en una sola operación.
func (r *ConfigCatalogoRepository) Upsert(ctx context.Context, c domain.ConfigCatalogo) (domain.ConfigCatalogo, error) {
	const q = `
		INSERT INTO config_catalogo (
		    empresa_id,
		    precio_minimo, precio_maximo,
		    carga_max_filas, carga_max_mb,
		    unidades_permitidas, afectaciones_permitidas,
		    actualizado_en
		) VALUES ($1,$2,$3,$4,$5,$6,$7, now())
		ON CONFLICT (empresa_id) DO UPDATE SET
		    precio_minimo           = EXCLUDED.precio_minimo,
		    precio_maximo           = EXCLUDED.precio_maximo,
		    carga_max_filas         = EXCLUDED.carga_max_filas,
		    carga_max_mb            = EXCLUDED.carga_max_mb,
		    unidades_permitidas     = EXCLUDED.unidades_permitidas,
		    afectaciones_permitidas = EXCLUDED.afectaciones_permitidas,
		    actualizado_en          = now()
		RETURNING
		    empresa_id,
		    precio_minimo, precio_maximo,
		    carga_max_filas, carga_max_mb,
		    unidades_permitidas, afectaciones_permitidas,
		    actualizado_en`

	var precioMax *string
	if c.PrecioMaximo != nil {
		s := c.PrecioMaximo.String()
		precioMax = &s
	}

	row := r.pool.QueryRow(ctx, q,
		c.EmpresaID,
		c.PrecioMinimo.String(),
		precioMax,
		c.CargaMaxFilas,
		c.CargaMaxMB,
		c.UnidadesPermitidas,
		c.AfectacionesPermitidas,
	)
	return scanConfigCatalogo(row)
}

func scanConfigCatalogo(row pgx.Row) (domain.ConfigCatalogo, error) {
	var (
		c            domain.ConfigCatalogo
		precioMin    string
		precioMaxStr *string
	)
	err := row.Scan(
		&c.EmpresaID,
		&precioMin,
		&precioMaxStr,
		&c.CargaMaxFilas,
		&c.CargaMaxMB,
		&c.UnidadesPermitidas,
		&c.AfectacionesPermitidas,
		&c.ActualizadoEn,
	)
	if err != nil {
		return domain.ConfigCatalogo{}, err
	}
	c.PrecioMinimo, err = decimal.NewFromString(precioMin)
	if err != nil {
		return domain.ConfigCatalogo{}, err
	}
	if precioMaxStr != nil {
		d, err := decimal.NewFromString(*precioMaxStr)
		if err != nil {
			return domain.ConfigCatalogo{}, err
		}
		c.PrecioMaximo = &d
	}
	return c, nil
}
