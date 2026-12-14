package postgres

import (
	"context"
	"errors"
	"fmt"
	facturaciondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"regexp"
	"strconv"
	"strings"
	"time"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// Catálogos SUNAT que administra el superadmin.
const (
	CatalogoUnidades     = "03"
	CatalogoAfectaciones = "07"
	// CatalogoMotivosNC: tipos de nota de crédito (catálogo 09).
	CatalogoMotivosNC = "09"
)

// ItemCatalogo es una fila de un catálogo SUNAT.
type ItemCatalogo struct {
	Catalogo       string    `json:"catalogo"`
	Codigo         string    `json:"codigo"`
	Descripcion    string    `json:"descripcion"`
	Valor          *string   `json:"valor,omitempty"`
	Soportado      bool      `json:"soportado"`
	Habilitado     bool      `json:"habilitado"`
	Oficial        bool      `json:"oficial"`
	Orden          int       `json:"orden"`
	Uso            int64     `json:"uso"`
	ActualizadoEn  time.Time `json:"actualizado_en"`
	ActualizadoPor *string   `json:"actualizado_por,omitempty"`
}

// CambioItemCatalogo: campos nil no se tocan.
type CambioItemCatalogo struct {
	Descripcion *string
	Habilitado  *bool
	Orden       *int
}

// Parametro es un parámetro de plataforma editable por el superadmin.
type Parametro struct {
	Clave          string    `json:"clave"`
	Valor          string    `json:"valor"`
	Tipo           string    `json:"tipo"`
	Minimo         *string   `json:"minimo,omitempty"`
	Maximo         *string   `json:"maximo,omitempty"`
	Grupo          string    `json:"grupo"`
	Descripcion    string    `json:"descripcion"`
	ActualizadoEn  time.Time `json:"actualizado_en"`
	ActualizadoPor *string   `json:"actualizado_por,omitempty"`
}

// CatalogosPlataforma guarda los catálogos SUNAT y los parámetros de plataforma.
type CatalogosPlataforma struct {
	pool *pgxpool.Pool
}

func NewCatalogosPlataforma(pool *pgxpool.Pool) *CatalogosPlataforma {
	return &CatalogosPlataforma{pool: pool}
}

func catalogoValido(c string) bool {
	return c == CatalogoUnidades || c == CatalogoAfectaciones || c == CatalogoMotivosNC
}

// usoSQL cuenta los productos que usan el código (unidad o afectación).
const usoSQL = `CASE c.catalogo
  WHEN '03' THEN (SELECT count(*) FROM productos p WHERE p.unidad = c.codigo)
  WHEN '09' THEN (SELECT count(*) FROM comprobantes n WHERE n.tipo = 'nota_credito' AND n.nc_motivo = c.codigo)
  ELSE (SELECT count(*) FROM productos p WHERE c.valor IS NOT NULL AND p.afectacion = c.valor) END`

// Listar devuelve un catálogo (o todos si catalogo es "").
func (r *CatalogosPlataforma) Listar(ctx context.Context, catalogo string, soloHabilitados bool) ([]ItemCatalogo, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT c.catalogo, c.codigo, c.descripcion, c.valor, c.soportado, c.habilitado, c.oficial, c.orden,
		       `+usoSQL+`, c.actualizado_en, c.actualizado_por
		FROM catalogo_sunat c
		WHERE ($1 = '' OR c.catalogo = $1) AND (NOT $2 OR c.habilitado)
		ORDER BY c.catalogo, c.orden, c.codigo`, catalogo, soloHabilitados)
	if err != nil {
		return nil, fmt.Errorf("listar catálogo sunat: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ItemCatalogo, error) {
		var i ItemCatalogo
		err := row.Scan(&i.Catalogo, &i.Codigo, &i.Descripcion, &i.Valor, &i.Soportado, &i.Habilitado,
			&i.Oficial, &i.Orden, &i.Uso, &i.ActualizadoEn, &i.ActualizadoPor)
		return i, err
	})
}

func (r *CatalogosPlataforma) obtener(ctx context.Context, catalogo, codigo string) (ItemCatalogo, error) {
	var i ItemCatalogo
	err := r.pool.QueryRow(ctx, `
		SELECT c.catalogo, c.codigo, c.descripcion, c.valor, c.soportado, c.habilitado, c.oficial, c.orden,
		       `+usoSQL+`, c.actualizado_en, c.actualizado_por
		FROM catalogo_sunat c WHERE c.catalogo = $1 AND c.codigo = $2`, catalogo, codigo).
		Scan(&i.Catalogo, &i.Codigo, &i.Descripcion, &i.Valor, &i.Soportado, &i.Habilitado,
			&i.Oficial, &i.Orden, &i.Uso, &i.ActualizadoEn, &i.ActualizadoPor)
	if errors.Is(err, pgx.ErrNoRows) {
		return ItemCatalogo{}, fmt.Errorf("%w: código %s del catálogo %s", gestiondomain.ErrNoEncontrado, codigo, catalogo)
	}
	return i, err
}

var (
	reCodigoUnidad     = regexp.MustCompile(`^[A-Z0-9]{1,3}$`)
	reCodigoAfectacion = regexp.MustCompile(`^[0-9]{2}$`)
)

// Crear agrega un código. Las afectaciones nuevas entran como no soportadas:
// el sistema no sabe calcularlas, así que no pueden habilitarse.
func (r *CatalogosPlataforma) Crear(ctx context.Context, catalogo, codigo, descripcion string, actor string) (ItemCatalogo, error) {
	codigo = strings.ToUpper(strings.TrimSpace(codigo))
	descripcion = strings.TrimSpace(descripcion)
	switch {
	case !catalogoValido(catalogo):
		return ItemCatalogo{}, fmt.Errorf("%w: catálogo desconocido %q", gestiondomain.ErrInvalido, catalogo)
	case catalogo == CatalogoUnidades && !reCodigoUnidad.MatchString(codigo):
		return ItemCatalogo{}, fmt.Errorf("%w: el código de unidad (UN/ECE rec 20) tiene de 1 a 3 letras o números", gestiondomain.ErrInvalido)
	case (catalogo == CatalogoAfectaciones || catalogo == CatalogoMotivosNC) && !reCodigoAfectacion.MatchString(codigo):
		return ItemCatalogo{}, fmt.Errorf("%w: el código de afectación tiene 2 dígitos", gestiondomain.ErrInvalido)
	case descripcion == "" || len(descripcion) > 120:
		return ItemCatalogo{}, fmt.Errorf("%w: descripción requerida (máximo 120 caracteres)", gestiondomain.ErrInvalido)
	}
	soportado := catalogo == CatalogoUnidades || (catalogo == CatalogoMotivosNC && facturaciondomain.MotivoNCSoportado(codigo))
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO catalogo_sunat (catalogo, codigo, descripcion, soportado, habilitado, oficial, orden, actualizado_por)
		VALUES ($1, $2, $3, $4, false, false,
		        COALESCE((SELECT max(orden) FROM catalogo_sunat WHERE catalogo = $1), 0) + 1, $5)
		ON CONFLICT (catalogo, codigo) DO NOTHING`, catalogo, codigo, descripcion, soportado, actor)
	if err != nil {
		return ItemCatalogo{}, fmt.Errorf("crear código de catálogo: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ItemCatalogo{}, fmt.Errorf("%w: el código %s ya existe en el catálogo %s", gestiondomain.ErrConflicto, codigo, catalogo)
	}
	return r.obtener(ctx, catalogo, codigo)
}

// Actualizar cambia descripción, orden o estado. No se puede habilitar un
// código no soportado ni dejar el catálogo sin ningún código habilitado.
func (r *CatalogosPlataforma) Actualizar(ctx context.Context, catalogo, codigo string, cambio CambioItemCatalogo, actor string) (ItemCatalogo, error) {
	actual, err := r.obtener(ctx, catalogo, codigo)
	if err != nil {
		return ItemCatalogo{}, err
	}
	if cambio.Descripcion != nil {
		d := strings.TrimSpace(*cambio.Descripcion)
		if d == "" || len(d) > 120 {
			return ItemCatalogo{}, fmt.Errorf("%w: descripción requerida (máximo 120 caracteres)", gestiondomain.ErrInvalido)
		}
		cambio.Descripcion = &d
	}
	if cambio.Orden != nil && (*cambio.Orden < 0 || *cambio.Orden > 10000) {
		return ItemCatalogo{}, fmt.Errorf("%w: orden entre 0 y 10000", gestiondomain.ErrInvalido)
	}
	if cambio.Habilitado != nil {
		if *cambio.Habilitado && !actual.Soportado {
			return ItemCatalogo{}, fmt.Errorf("%w: el código %s todavía no está soportado por el sistema (cálculo y XML)", gestiondomain.ErrNoPermitido, codigo)
		}
		if !*cambio.Habilitado && actual.Habilitado {
			if err := r.quedaAlguno(ctx, catalogo, codigo); err != nil {
				return ItemCatalogo{}, err
			}
		}
	}
	if _, err := r.pool.Exec(ctx, `
		UPDATE catalogo_sunat SET
		  descripcion = COALESCE($3, descripcion),
		  habilitado = COALESCE($4, habilitado),
		  orden = COALESCE($5, orden),
		  actualizado_en = now(), actualizado_por = $6
		WHERE catalogo = $1 AND codigo = $2`,
		catalogo, codigo, cambio.Descripcion, cambio.Habilitado, cambio.Orden, actor); err != nil {
		return ItemCatalogo{}, fmt.Errorf("actualizar código de catálogo: %w", err)
	}
	return r.obtener(ctx, catalogo, codigo)
}

func (r *CatalogosPlataforma) quedaAlguno(ctx context.Context, catalogo, codigo string) error {
	var otros int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM catalogo_sunat WHERE catalogo = $1 AND habilitado AND codigo <> $2`,
		catalogo, codigo).Scan(&otros); err != nil {
		return err
	}
	if otros == 0 {
		return fmt.Errorf("%w: el catálogo %s debe conservar al menos un código habilitado", gestiondomain.ErrNoPermitido, catalogo)
	}
	return nil
}

// Eliminar borra un código que ningún producto usa y lo quita de la
// configuración de las empresas. Si está en uso, solo puede deshabilitarse.
func (r *CatalogosPlataforma) Eliminar(ctx context.Context, catalogo, codigo string) error {
	actual, err := r.obtener(ctx, catalogo, codigo)
	if err != nil {
		return err
	}
	if actual.Uso > 0 {
		return fmt.Errorf("%w: %d productos usan %s; deshabilítalo en lugar de eliminarlo", gestiondomain.ErrNoPermitido, actual.Uso, codigo)
	}
	if actual.Habilitado {
		if err := r.quedaAlguno(ctx, catalogo, codigo); err != nil {
			return err
		}
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if catalogo == CatalogoUnidades {
		_, err = tx.Exec(ctx, `UPDATE config_catalogo SET unidades_permitidas = array_remove(unidades_permitidas, $1)`, codigo)
	} else if actual.Valor != nil {
		_, err = tx.Exec(ctx, `UPDATE config_catalogo SET afectaciones_permitidas = array_remove(afectaciones_permitidas, $1)`, *actual.Valor)
	}
	if err != nil {
		return fmt.Errorf("quitar código de la configuración de empresas: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM catalogo_sunat WHERE catalogo = $1 AND codigo = $2`, catalogo, codigo); err != nil {
		return fmt.Errorf("eliminar código de catálogo: %w", err)
	}
	return tx.Commit(ctx)
}

// MotivoNCHabilitado devuelve la descripción del motivo de nota de crédito
// si el superadmin lo tiene habilitado.
func (r *CatalogosPlataforma) MotivoNCHabilitado(ctx context.Context, codigo string) (string, bool, error) {
	var desc string
	err := r.pool.QueryRow(ctx, `SELECT descripcion FROM catalogo_sunat WHERE catalogo = '09' AND codigo = $1 AND habilitado`, codigo).Scan(&desc)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return desc, true, nil
}

// ------------------------------------------------------------- parámetros

func (r *CatalogosPlataforma) Parametros(ctx context.Context) ([]Parametro, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT clave, valor, tipo, minimo::text, maximo::text, grupo, descripcion, actualizado_en, actualizado_por
		FROM parametros_plataforma ORDER BY grupo, clave`)
	if err != nil {
		return nil, fmt.Errorf("listar parámetros: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Parametro, error) {
		var p Parametro
		err := row.Scan(&p.Clave, &p.Valor, &p.Tipo, &p.Minimo, &p.Maximo, &p.Grupo, &p.Descripcion,
			&p.ActualizadoEn, &p.ActualizadoPor)
		return p, err
	})
}

// ActualizarParametro valida el tipo y el rango antes de guardar.
func (r *CatalogosPlataforma) ActualizarParametro(ctx context.Context, clave, valor, actor string) (Parametro, error) {
	var p Parametro
	err := r.pool.QueryRow(ctx, `SELECT clave, tipo, minimo::text, maximo::text FROM parametros_plataforma WHERE clave = $1`,
		clave).Scan(&p.Clave, &p.Tipo, &p.Minimo, &p.Maximo)
	if errors.Is(err, pgx.ErrNoRows) {
		return Parametro{}, fmt.Errorf("%w: parámetro %s", gestiondomain.ErrNoEncontrado, clave)
	}
	if err != nil {
		return Parametro{}, err
	}
	valor = strings.TrimSpace(valor)
	var n decimal.Decimal
	switch p.Tipo {
	case "entero":
		i, err := strconv.ParseInt(valor, 10, 64)
		if err != nil {
			return Parametro{}, fmt.Errorf("%w: %s debe ser un número entero", gestiondomain.ErrInvalido, clave)
		}
		n = decimal.NewFromInt(i)
		valor = n.String()
	default:
		d, err := decimal.NewFromString(valor)
		if err != nil {
			return Parametro{}, fmt.Errorf("%w: %s debe ser un número", gestiondomain.ErrInvalido, clave)
		}
		n = d
		valor = d.String()
	}
	if p.Minimo != nil {
		if min, err := decimal.NewFromString(*p.Minimo); err == nil && n.LessThan(min) {
			return Parametro{}, fmt.Errorf("%w: %s debe ser al menos %s", gestiondomain.ErrInvalido, clave, min.String())
		}
	}
	if p.Maximo != nil {
		if max, err := decimal.NewFromString(*p.Maximo); err == nil && n.GreaterThan(max) {
			return Parametro{}, fmt.Errorf("%w: %s no puede pasar de %s", gestiondomain.ErrInvalido, clave, max.String())
		}
	}
	if _, err := r.pool.Exec(ctx, `UPDATE parametros_plataforma SET valor = $2, actualizado_en = now(), actualizado_por = $3 WHERE clave = $1`,
		clave, valor, actor); err != nil {
		return Parametro{}, fmt.Errorf("actualizar parámetro: %w", err)
	}
	lista, err := r.Parametros(ctx)
	if err != nil {
		return Parametro{}, err
	}
	for _, q := range lista {
		if q.Clave == clave {
			return q, nil
		}
	}
	return Parametro{}, fmt.Errorf("%w: parámetro %s", gestiondomain.ErrNoEncontrado, clave)
}

// parametroEntero lee un parámetro entero; si falta o es inválido devuelve def.
func parametroEntero(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, clave string, def int) int {
	var v string
	if err := q.QueryRow(ctx, `SELECT valor FROM parametros_plataforma WHERE clave = $1`, clave).Scan(&v); err != nil {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

// ------------------------------------------------------------- cajeros

// LimiteCajeros devuelve el máximo (nil = sin límite) y los cajeros activos.
func (r *CatalogosPlataforma) LimiteCajeros(ctx context.Context, empresaID string) (*int, int, error) {
	var max *int
	var activos int
	err := r.pool.QueryRow(ctx, `
		SELECT e.max_cajeros,
		       (SELECT count(*) FROM usuarios u WHERE u.empresa_id = e.id AND u.rol = 'cajero' AND u.activo)
		FROM empresas e WHERE e.id = $1`, empresaID).Scan(&max, &activos)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, fmt.Errorf("%w: empresa", gestiondomain.ErrNoEncontrado)
	}
	return max, activos, err
}

// FijarLimiteCajeros: 0 = sin límite. No puede quedar por debajo de los
// cajeros activos (primero hay que desactivar).
func (r *CatalogosPlataforma) FijarLimiteCajeros(ctx context.Context, empresaID string, max int) error {
	if max < 0 || max > 10000 {
		return fmt.Errorf("%w: el límite de cajeros va de 0 (sin límite) a 10000", gestiondomain.ErrInvalido)
	}
	_, activos, err := r.LimiteCajeros(ctx, empresaID)
	if err != nil {
		return err
	}
	if max > 0 && max < activos {
		return fmt.Errorf("%w: la empresa tiene %d cajeros activos; desactiva algunos antes de bajar el límite a %d",
			gestiondomain.ErrNoPermitido, activos, max)
	}
	var valor *int
	if max > 0 {
		valor = &max
	}
	_, err = r.pool.Exec(ctx, `UPDATE empresas SET max_cajeros = $2 WHERE id = $1`, empresaID, valor)
	return err
}
