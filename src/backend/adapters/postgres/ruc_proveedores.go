package postgres

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/consultaruc"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/secrets"
)

// ProveedorRUC es la configuración de un proveedor, sin el token.
type ProveedorRUC struct {
	consultaruc.Info
	Activo         bool       `json:"activo"`
	Prioridad      int        `json:"prioridad"`
	TieneToken     bool       `json:"tiene_token"`
	TokenFinal     string     `json:"token_final,omitempty"`
	Consultas      int64      `json:"consultas"`
	Errores        int64      `json:"errores"`
	Hoy            int64      `json:"consultas_hoy"`
	Mes            int64      `json:"consultas_mes"`
	CupoMensual    *int       `json:"cupo_mensual,omitempty"`
	CupoAgotado    bool       `json:"cupo_agotado"`
	UltimoUso      *time.Time `json:"ultimo_uso,omitempty"`
	UltimoError    string     `json:"ultimo_error,omitempty"`
	UltimoErrorEn  *time.Time `json:"ultimo_error_en,omitempty"`
	ActualizadoEn  time.Time  `json:"actualizado_en"`
	ActualizadoPor string     `json:"actualizado_por,omitempty"`
}

// CambioProveedor: campos nil no se tocan. Token "" borra el token.
type CambioProveedor struct {
	Activo    *bool
	Prioridad *int
	Token     *string
	// CupoMensual: 0 quita el límite.
	CupoMensual *int
}

// UsoDiario es el uso de una fuente en un día de Lima.
type UsoDiario struct {
	Proveedor     string `json:"proveedor"`
	Dia           string `json:"dia"`
	Origen        string `json:"origen"`
	Consultas     int    `json:"consultas"`
	Exitos        int    `json:"exitos"`
	NoEncontrados int    `json:"no_encontrados"`
	Errores       int    `json:"errores"`
}

// Origen de una consulta, para separar el uso real de las pruebas.
const (
	OrigenAlta   = "alta"
	OrigenPrueba = "prueba"
)

// diaLima es el día calendario de Perú en SQL.
const diaLima = `(now() AT TIME ZONE 'America/Lima')::date`

// EstadoPadron resume la copia local del padrón reducido.
type EstadoPadron struct {
	Cargado        bool       `json:"cargado"`
	ImportadoEn    *time.Time `json:"importado_en,omitempty"`
	Contribuyentes int64      `json:"contribuyentes_aprox"`
}

// ConsultaRUC consulta los proveedores activos en orden de prioridad y, si
// ninguno responde, el padrón local. Implementa plataforma/app.ConsultaRUC.
type ConsultaRUC struct {
	pool   *pgxpool.Pool
	cipher *secrets.Cipher
	padron *PadronRUC
	HTTP   *http.Client
	// BaseURLs reemplaza la dirección de un proveedor (pruebas).
	BaseURLs map[string]string
}

func NewConsultaRUC(pool *pgxpool.Pool, cipher *secrets.Cipher, padron *PadronRUC) *ConsultaRUC {
	return &ConsultaRUC{pool: pool, cipher: cipher, padron: padron}
}

func (c *ConsultaRUC) Consultar(ctx context.Context, ruc string) (plataformadomain.VerificacionRUC, error) {
	activos, err := c.cargar(ctx, true)
	if err != nil {
		return plataformadomain.VerificacionRUC{}, err
	}
	for _, p := range activos {
		if p.cupoAgotado {
			log.Printf("consulta ruc: proveedor %s sin cupo mensual; se salta", p.ID)
			continue
		}
		v, err := c.consultarCon(ctx, p, ruc, OrigenAlta)
		if errors.Is(err, consultaruc.ErrNoAplica) {
			continue
		}
		if err != nil {
			log.Printf("consulta ruc: proveedor %s: %v", p.ID, err)
			continue
		}
		return v, nil
	}
	return c.consultarPadron(ctx, ruc, OrigenAlta)
}

func (c *ConsultaRUC) consultarPadron(ctx context.Context, ruc, origen string) (plataformadomain.VerificacionRUC, error) {
	if c.padron == nil {
		return plataformadomain.VerificacionRUC{}, plataformadomain.ErrPadronNoDisponible
	}
	v, err := c.padron.Consultar(ctx, ruc)
	if errors.Is(err, plataformadomain.ErrPadronNoDisponible) {
		return v, err
	}
	switch {
	case err != nil:
		c.registrar(ctx, "padron", origen, err)
	case !v.Encontrado:
		c.registrar(ctx, "padron", origen, consultaruc.ErrNoEncontrado)
	default:
		c.registrar(ctx, "padron", origen, nil)
	}
	return v, err
}

// Probar consulta un proveedor concreto (aunque esté inactivo) o, con id
// "padron", la copia local; registra el uso como una consulta normal.
func (c *ConsultaRUC) Probar(ctx context.Context, id, ruc string) (plataformadomain.VerificacionRUC, error) {
	if id == "" {
		return c.Consultar(ctx, ruc)
	}
	if id == "padron" {
		return c.consultarPadron(ctx, ruc, OrigenPrueba)
	}
	todos, err := c.cargar(ctx, false)
	if err != nil {
		return plataformadomain.VerificacionRUC{}, err
	}
	for _, p := range todos {
		if p.ID == id {
			return c.consultarCon(ctx, p, ruc, OrigenPrueba)
		}
	}
	return plataformadomain.VerificacionRUC{}, fmt.Errorf("%w: proveedor %s", gestiondomain.ErrNoEncontrado, id)
}

type proveedorCargado struct {
	ID          string
	token       string
	info        consultaruc.Info
	cupoAgotado bool
}

func (c *ConsultaRUC) consultarCon(ctx context.Context, p proveedorCargado, ruc, origen string) (plataformadomain.VerificacionRUC, error) {
	if p.token == "" && !p.info.SinToken {
		return plataformadomain.VerificacionRUC{}, fmt.Errorf("%w: el proveedor %s no tiene token", consultaruc.ErrToken, p.ID)
	}
	cliente, err := consultaruc.Nuevo(p.ID, p.token, c.BaseURLs[p.ID], c.HTTP)
	if err != nil {
		return plataformadomain.VerificacionRUC{}, err
	}
	r, err := cliente.Consultar(ctx, ruc)
	if errors.Is(err, consultaruc.ErrNoAplica) {
		return plataformadomain.VerificacionRUC{}, err
	}
	c.registrar(ctx, p.ID, origen, err)
	if errors.Is(err, consultaruc.ErrNoEncontrado) {
		return plataformadomain.VerificacionRUC{Fuente: p.ID}, nil
	}
	if err != nil {
		return plataformadomain.VerificacionRUC{}, err
	}
	return plataformadomain.VerificacionRUC{
		Fuente: p.ID, Encontrado: true, RazonSocial: r.RazonSocial, Estado: r.Estado, Condicion: r.Condicion,
		Direccion: r.Direccion, TipoContribuyente: r.TipoContribuyente, Actividades: r.Actividades,
	}, nil
}

// registrar suma la consulta al total del proveedor y al uso del día.
func (c *ConsultaRUC) registrar(ctx context.Context, id, origen string, err error) {
	ctx = context.WithoutCancel(ctx)
	exito, noEncontrado, fallo := 0, 0, 0
	switch {
	case err == nil:
		exito = 1
	case errors.Is(err, consultaruc.ErrNoEncontrado):
		noEncontrado = 1
	default:
		fallo = 1
	}
	if _, e := c.pool.Exec(ctx, `
		INSERT INTO ruc_proveedor_uso (proveedor, dia, origen, consultas, exitos, no_encontrados, errores)
		VALUES ($1, `+diaLima+`, $2, 1, $3, $4, $5)
		ON CONFLICT (proveedor, dia, origen) DO UPDATE SET
		  consultas = ruc_proveedor_uso.consultas + 1,
		  exitos = ruc_proveedor_uso.exitos + EXCLUDED.exitos,
		  no_encontrados = ruc_proveedor_uso.no_encontrados + EXCLUDED.no_encontrados,
		  errores = ruc_proveedor_uso.errores + EXCLUDED.errores`,
		id, origen, exito, noEncontrado, fallo); e != nil {
		log.Printf("consulta ruc: registrar uso diario de %s: %v", id, e)
	}
	if id == "padron" {
		return
	}
	var q string
	var args []any
	if fallo == 0 {
		q, args = `UPDATE ruc_proveedores SET consultas = consultas + 1, ultimo_uso = now() WHERE id = $1`, []any{id}
	} else {
		q, args = `UPDATE ruc_proveedores SET consultas = consultas + 1, errores = errores + 1, ultimo_uso = now(),
		             ultimo_error = $2, ultimo_error_en = now() WHERE id = $1`, []any{id, truncar(err.Error(), 300)}
	}
	if _, e := c.pool.Exec(ctx, q, args...); e != nil {
		log.Printf("consulta ruc: registrar uso de %s: %v", id, e)
	}
}

// Uso devuelve el uso diario de los últimos días (incluido hoy), más reciente primero.
func (c *ConsultaRUC) Uso(ctx context.Context, dias int) ([]UsoDiario, error) {
	if dias <= 0 || dias > 366 {
		dias = 30
	}
	rows, err := c.pool.Query(ctx, `
		SELECT proveedor, to_char(dia, 'YYYY-MM-DD'), origen, consultas, exitos, no_encontrados, errores
		FROM ruc_proveedor_uso
		WHERE dia > `+diaLima+` - $1::int
		ORDER BY dia DESC, proveedor, origen`, dias)
	if err != nil {
		return nil, fmt.Errorf("uso consulta ruc: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (UsoDiario, error) {
		var u UsoDiario
		err := row.Scan(&u.Proveedor, &u.Dia, &u.Origen, &u.Consultas, &u.Exitos, &u.NoEncontrados, &u.Errores)
		return u, err
	})
}

func (c *ConsultaRUC) cargar(ctx context.Context, soloActivos bool) ([]proveedorCargado, error) {
	rows, err := c.pool.Query(ctx, `
		SELECT p.id, p.token_enc,
		       p.cupo_mensual IS NOT NULL AND p.cupo_mensual > 0 AND COALESCE((
		         SELECT sum(u.consultas) FROM ruc_proveedor_uso u
		         WHERE u.proveedor = p.id AND u.dia >= date_trunc('month', `+diaLima+`)::date), 0) >= p.cupo_mensual
		FROM ruc_proveedores p
		WHERE NOT $1 OR p.activo ORDER BY p.prioridad, p.id`, soloActivos)
	if err != nil {
		return nil, fmt.Errorf("cargar proveedores ruc: %w", err)
	}
	defer rows.Close()
	var out []proveedorCargado
	for rows.Next() {
		var id string
		var enc []byte
		var agotado bool
		if err := rows.Scan(&id, &enc, &agotado); err != nil {
			return nil, err
		}
		info, ok := infoProveedor(id)
		if !ok {
			continue
		}
		p := proveedorCargado{ID: id, info: info, cupoAgotado: agotado}
		if len(enc) > 0 {
			if c.cipher == nil {
				log.Printf("consulta ruc: %s tiene token pero falta SECRETS_MASTER_KEY", id)
			} else if plano, err := c.cipher.Decrypt(enc); err != nil {
				log.Printf("consulta ruc: descifrar token de %s: %v", id, err)
			} else {
				p.token = string(plano)
			}
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Listar devuelve la configuración de todos los proveedores.
func (c *ConsultaRUC) Listar(ctx context.Context) ([]ProveedorRUC, error) {
	rows, err := c.pool.Query(ctx, `
		SELECT p.id, p.activo, p.prioridad, p.token_enc IS NOT NULL, p.token_final, p.consultas, p.errores,
		       p.ultimo_uso, p.ultimo_error, p.ultimo_error_en, p.actualizado_en, p.actualizado_por,
		       COALESCE((SELECT sum(u.consultas) FROM ruc_proveedor_uso u
		                 WHERE u.proveedor = p.id AND u.dia = `+diaLima+`), 0),
		       COALESCE((SELECT sum(u.consultas) FROM ruc_proveedor_uso u
		                 WHERE u.proveedor = p.id AND u.dia >= date_trunc('month', `+diaLima+`)::date), 0),
		       p.cupo_mensual
		FROM ruc_proveedores p ORDER BY p.prioridad, p.id`)
	if err != nil {
		return nil, fmt.Errorf("listar proveedores ruc: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ProveedorRUC, error) {
		var p ProveedorRUC
		err := row.Scan(&p.ID, &p.Activo, &p.Prioridad, &p.TieneToken, &p.TokenFinal, &p.Consultas, &p.Errores,
			&p.UltimoUso, &p.UltimoError, &p.UltimoErrorEn, &p.ActualizadoEn, &p.ActualizadoPor,
			&p.Hoy, &p.Mes, &p.CupoMensual)
		p.CupoAgotado = p.CupoMensual != nil && *p.CupoMensual > 0 && p.Mes >= int64(*p.CupoMensual)
		if info, ok := infoProveedor(p.ID); ok {
			id := p.ID
			p.Info = info
			p.ID = id
		}
		return p, err
	})
}

// Actualizar cambia la configuración de un proveedor.
func (c *ConsultaRUC) Actualizar(ctx context.Context, id, actor string, cambio CambioProveedor) (ProveedorRUC, error) {
	info, ok := infoProveedor(id)
	if !ok {
		return ProveedorRUC{}, fmt.Errorf("%w: proveedor %s", gestiondomain.ErrNoEncontrado, id)
	}
	var enc []byte
	final := ""
	tocarToken := cambio.Token != nil
	if tocarToken {
		token := strings.TrimSpace(*cambio.Token)
		if token != "" {
			if info.SinToken {
				return ProveedorRUC{}, fmt.Errorf("%w: el proveedor %s no usa token", gestiondomain.ErrInvalido, id)
			}
			if c.cipher == nil {
				return ProveedorRUC{}, fmt.Errorf("%w: falta SECRETS_MASTER_KEY para guardar el token", gestiondomain.ErrInvalido)
			}
			var err error
			if enc, err = c.cipher.Encrypt([]byte(token)); err != nil {
				return ProveedorRUC{}, fmt.Errorf("cifrar token: %w", err)
			}
			if len(token) > 4 {
				final = token[len(token)-4:]
			}
		}
	}
	if cambio.CupoMensual != nil && (*cambio.CupoMensual < 0 || *cambio.CupoMensual > 10_000_000) {
		return ProveedorRUC{}, fmt.Errorf("%w: cupo mensual entre 0 y 10000000", gestiondomain.ErrInvalido)
	}
	if cambio.Prioridad != nil && (*cambio.Prioridad < 0 || *cambio.Prioridad > 1000) {
		return ProveedorRUC{}, fmt.Errorf("%w: prioridad entre 0 y 1000", gestiondomain.ErrInvalido)
	}
	tag, err := c.pool.Exec(ctx, `
		UPDATE ruc_proveedores SET
		  activo = COALESCE($2, activo),
		  prioridad = COALESCE($3, prioridad),
		  token_enc = CASE WHEN $4 THEN $5 ELSE token_enc END,
		  token_final = CASE WHEN $4 THEN $6 ELSE token_final END,
		  ultimo_error = CASE WHEN $4 THEN '' ELSE ultimo_error END,
		  cupo_mensual = CASE WHEN $8::int IS NULL THEN cupo_mensual WHEN $8 = 0 THEN NULL ELSE $8 END,
		  actualizado_en = now(), actualizado_por = $7
		WHERE id = $1`, id, cambio.Activo, cambio.Prioridad, tocarToken, enc, final, actor, cambio.CupoMensual)
	if err != nil {
		return ProveedorRUC{}, fmt.Errorf("actualizar proveedor ruc: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ProveedorRUC{}, fmt.Errorf("%w: proveedor %s", gestiondomain.ErrNoEncontrado, id)
	}
	todos, err := c.Listar(ctx)
	if err != nil {
		return ProveedorRUC{}, err
	}
	for _, p := range todos {
		if p.ID == id {
			return p, nil
		}
	}
	return ProveedorRUC{}, gestiondomain.ErrNoEncontrado
}

// EstadoPadron informa si hay padrón y cuántas filas tiene (estimado: contar
// 18 millones de filas exactas tarda segundos).
func (c *ConsultaRUC) EstadoPadron(ctx context.Context) (EstadoPadron, error) {
	var e EstadoPadron
	err := c.pool.QueryRow(ctx, `SELECT importado_en FROM padron_ruc LIMIT 1`).Scan(&e.ImportadoEn)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return e, fmt.Errorf("estado padron: %w", err)
	}
	e.Cargado = e.ImportadoEn != nil
	if e.Cargado {
		_ = c.pool.QueryRow(ctx, `
			SELECT GREATEST(reltuples, 0)::bigint FROM pg_class
			WHERE oid = to_regclass('padron_ruc')`).Scan(&e.Contribuyentes)
		if e.Contribuyentes == 0 {
			_ = c.pool.QueryRow(ctx, `SELECT count(*) FROM padron_ruc`).Scan(&e.Contribuyentes)
		}
	}
	return e, nil
}

func infoProveedor(id string) (consultaruc.Info, bool) {
	for _, p := range consultaruc.Proveedores {
		if p.ID == id {
			return p, true
		}
	}
	return consultaruc.Info{}, false
}

func truncar(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
