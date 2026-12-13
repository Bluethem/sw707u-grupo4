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
}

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
		v, err := c.consultarCon(ctx, p, ruc)
		if errors.Is(err, consultaruc.ErrNoAplica) {
			continue
		}
		if err != nil {
			log.Printf("consulta ruc: proveedor %s: %v", p.ID, err)
			continue
		}
		return v, nil
	}
	if c.padron == nil {
		return plataformadomain.VerificacionRUC{}, plataformadomain.ErrPadronNoDisponible
	}
	return c.padron.Consultar(ctx, ruc)
}

// Probar consulta un proveedor concreto (aunque esté inactivo) o, con id
// "padron", la copia local; registra el uso como una consulta normal.
func (c *ConsultaRUC) Probar(ctx context.Context, id, ruc string) (plataformadomain.VerificacionRUC, error) {
	if id == "" {
		return c.Consultar(ctx, ruc)
	}
	if id == "padron" {
		if c.padron == nil {
			return plataformadomain.VerificacionRUC{}, plataformadomain.ErrPadronNoDisponible
		}
		return c.padron.Consultar(ctx, ruc)
	}
	todos, err := c.cargar(ctx, false)
	if err != nil {
		return plataformadomain.VerificacionRUC{}, err
	}
	for _, p := range todos {
		if p.ID == id {
			return c.consultarCon(ctx, p, ruc)
		}
	}
	return plataformadomain.VerificacionRUC{}, fmt.Errorf("%w: proveedor %s", gestiondomain.ErrNoEncontrado, id)
}

type proveedorCargado struct {
	ID    string
	token string
	info  consultaruc.Info
}

func (c *ConsultaRUC) consultarCon(ctx context.Context, p proveedorCargado, ruc string) (plataformadomain.VerificacionRUC, error) {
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
	c.registrar(ctx, p.ID, err)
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

func (c *ConsultaRUC) registrar(ctx context.Context, id string, err error) {
	var q string
	var args []any
	if err == nil || errors.Is(err, consultaruc.ErrNoEncontrado) {
		q, args = `UPDATE ruc_proveedores SET consultas = consultas + 1, ultimo_uso = now() WHERE id = $1`, []any{id}
	} else {
		q, args = `UPDATE ruc_proveedores SET consultas = consultas + 1, errores = errores + 1, ultimo_uso = now(),
		             ultimo_error = $2, ultimo_error_en = now() WHERE id = $1`, []any{id, truncar(err.Error(), 300)}
	}
	if _, e := c.pool.Exec(context.WithoutCancel(ctx), q, args...); e != nil {
		log.Printf("consulta ruc: registrar uso de %s: %v", id, e)
	}
}

func (c *ConsultaRUC) cargar(ctx context.Context, soloActivos bool) ([]proveedorCargado, error) {
	rows, err := c.pool.Query(ctx, `
		SELECT id, token_enc FROM ruc_proveedores
		WHERE NOT $1 OR activo ORDER BY prioridad, id`, soloActivos)
	if err != nil {
		return nil, fmt.Errorf("cargar proveedores ruc: %w", err)
	}
	defer rows.Close()
	var out []proveedorCargado
	for rows.Next() {
		var id string
		var enc []byte
		if err := rows.Scan(&id, &enc); err != nil {
			return nil, err
		}
		info, ok := infoProveedor(id)
		if !ok {
			continue
		}
		p := proveedorCargado{ID: id, info: info}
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
		SELECT id, activo, prioridad, token_enc IS NOT NULL, token_final, consultas, errores,
		       ultimo_uso, ultimo_error, ultimo_error_en, actualizado_en, actualizado_por
		FROM ruc_proveedores ORDER BY prioridad, id`)
	if err != nil {
		return nil, fmt.Errorf("listar proveedores ruc: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ProveedorRUC, error) {
		var p ProveedorRUC
		err := row.Scan(&p.ID, &p.Activo, &p.Prioridad, &p.TieneToken, &p.TokenFinal, &p.Consultas, &p.Errores,
			&p.UltimoUso, &p.UltimoError, &p.UltimoErrorEn, &p.ActualizadoEn, &p.ActualizadoPor)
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
		  actualizado_en = now(), actualizado_por = $7
		WHERE id = $1`, id, cambio.Activo, cambio.Prioridad, tocarToken, enc, final, actor)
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
