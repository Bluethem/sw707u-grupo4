package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Comprobante struct{}

func NewComprobante() *Comprobante {
	return &Comprobante{}
}

type ComprobanteQuery struct {
	pool *pgxpool.Pool
}

func NewComprobanteQuery(pool *pgxpool.Pool) *ComprobanteQuery {
	return &ComprobanteQuery{pool: pool}
}

func (r *ComprobanteQuery) GetByComprobanteID(ctx context.Context, id string) (*domain.Comprobante, error) {
	c, err := scanComprobante(r.pool.QueryRow(ctx, `
		SELECT id, empresa_id, tipo, serie, numero, estado,
		       cliente_tipo, cliente_numero, cliente_razon,
		       valor_venta, igv, total, idempotency_key, baja_motivo, creado_en,
		       COALESCE(ref_comprobante_id, ''), nc_motivo, nc_sustento, sunat_codigo, sunat_mensaje
		FROM comprobantes
		WHERE id = $1`,
		id,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("obtener comprobante por id: %w", err)
	}
	return loadLineas(ctx, r.pool, c)
}

func (r *ComprobanteQuery) UpdateEstado(
	ctx context.Context,
	id string,
	estado domain.EstadoComprobante,
) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE comprobantes SET estado = $2 WHERE id = $1`,
		id, estado,
	)
	if err != nil {
		return fmt.Errorf("actualizar estado comprobante: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("actualizar estado comprobante: %q no encontrado", id)
	}
	return nil
}

func (r *ComprobanteQuery) GetByID(
	ctx context.Context,
	empresaID string,
	id string,
) (*domain.Comprobante, error) {
	c, err := scanComprobante(r.pool.QueryRow(ctx, `
		SELECT id, empresa_id, tipo, serie, numero, estado,
		       cliente_tipo, cliente_numero, cliente_razon,
		       valor_venta, igv, total, idempotency_key, baja_motivo, creado_en,
		       COALESCE(ref_comprobante_id, ''), nc_motivo, nc_sustento, sunat_codigo, sunat_mensaje
		FROM comprobantes
		WHERE id = $1 AND empresa_id = $2`,
		id, empresaID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("obtener comprobante: %w", err)
	}
	return loadLineas(ctx, r.pool, c)
}

type lineasQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// loadReferencia completa el tipo, la serie y el número del comprobante que
// modifica una nota de crédito.
func loadReferencia(ctx context.Context, q lineasQuerier, c *domain.Comprobante) error {
	if c.Referencia == nil || c.Referencia.ComprobanteID == "" {
		return nil
	}
	err := q.QueryRow(ctx, `SELECT tipo, serie, numero FROM comprobantes WHERE id = $1`,
		c.Referencia.ComprobanteID).Scan(&c.Referencia.Tipo, &c.Referencia.Serie, &c.Referencia.Numero)
	if err != nil {
		return fmt.Errorf("obtener comprobante de referencia: %w", err)
	}
	return nil
}

func loadLineas(ctx context.Context, q lineasQuerier, c *domain.Comprobante) (*domain.Comprobante, error) {
	if err := loadReferencia(ctx, q, c); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `
		SELECT id, COALESCE(ref_linea_id, 0), producto_id, codigo, descripcion, unidad, cantidad, precio_unit, afectacion, valor_venta, igv, total
		FROM comprobante_lineas
		WHERE comprobante_id = $1
		ORDER BY id`,
		c.ID,
	)
	if err != nil {
		return nil, fmt.Errorf("obtener lineas de comprobante: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var linea domain.LineaComprobante
		if err := rows.Scan(
			&linea.ID, &linea.RefLineaID,
			&linea.ProductoID, &linea.Codigo, &linea.Descripcion, &linea.Unidad,
			&linea.Cantidad, &linea.PrecioUnit, &linea.Afectacion,
			&linea.ValorVenta, &linea.IGV, &linea.Total,
		); err != nil {
			return nil, fmt.Errorf("leer linea de comprobante: %w", err)
		}
		c.Lineas = append(c.Lineas, linea)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer lineas de comprobante: %w", err)
	}
	return c, nil
}

func (r *ComprobanteQuery) List(
	ctx context.Context,
	empresaID string,
	f ports.ListFilter,
) ([]domain.Comprobante, int, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	} else if limit > 100 {
		limit = 100
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	var fechaDesde, fechaHastaExclusiva any
	if f.FechaDesde != nil {
		fechaDesde = *f.FechaDesde
	}
	if f.FechaHasta != nil {
		fechaHastaExclusiva = f.FechaHasta.AddDate(0, 0, 1)
	}
	serie := strings.ToUpper(strings.TrimSpace(f.Serie))
	q := strings.TrimSpace(f.Q)
	args := []any{empresaID, fechaDesde, fechaHastaExclusiva, f.Tipo, f.Estado, serie, f.Numero, q}
	const filtros = `
		FROM comprobantes
		WHERE empresa_id = $1
		  AND ($2::timestamptz IS NULL OR creado_en >= $2)
		  AND ($3::timestamptz IS NULL OR creado_en < $3)
		  AND ($4 = '' OR tipo = $4)
		  AND ($5 = '' OR estado = $5)
		  AND ($6 = '' OR upper(trim(serie)) = $6)
		  AND ($7::bigint IS NULL OR numero = $7)
		  AND ($8 = '' OR cliente_razon ILIKE '%' || $8 || '%'
		              OR COALESCE(cliente_numero, '') ILIKE '%' || $8 || '%')`

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*)`+filtros, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("contar comprobantes: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, empresa_id, tipo, serie, numero, estado,
		       cliente_tipo, cliente_numero, cliente_razon,
		       valor_venta, igv, total, idempotency_key, baja_motivo, creado_en,
		       COALESCE(ref_comprobante_id, ''), nc_motivo, nc_sustento, sunat_codigo, sunat_mensaje`+
		filtros+`
		ORDER BY creado_en DESC
		LIMIT $9 OFFSET $10`,
		append(args, limit, offset)...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("listar comprobantes: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Comprobante, 0)
	for rows.Next() {
		c, err := scanComprobante(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("leer comprobante: %w", err)
		}
		items = append(items, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("recorrer comprobantes: %w", err)
	}
	return items, total, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanComprobante(row rowScanner) (*domain.Comprobante, error) {
	c := &domain.Comprobante{}
	var clienteTipo, clienteNumero, clienteRazon *string
	var refID, ncMotivo, ncSustento string
	if err := row.Scan(
		&c.ID, &c.EmpresaID, &c.Tipo, &c.Serie, &c.Numero, &c.Estado,
		&clienteTipo, &clienteNumero, &clienteRazon,
		&c.ValorVenta, &c.IGV, &c.Total, &c.IdempotencyKey, &c.BajaMotivo, &c.CreadoEn,
		&refID, &ncMotivo, &ncSustento, &c.SunatCodigo, &c.SunatMensaje,
	); err != nil {
		return nil, err
	}
	if refID != "" {
		c.Referencia = &domain.ReferenciaNota{ComprobanteID: refID, Motivo: ncMotivo, Sustento: ncSustento}
	}
	if clienteTipo != nil || clienteNumero != nil || clienteRazon != nil {
		c.Cliente = &domain.DatosCliente{}
		if clienteTipo != nil {
			c.Cliente.TipoDoc = *clienteTipo
		}
		if clienteNumero != nil {
			c.Cliente.Numero = *clienteNumero
		}
		if clienteRazon != nil {
			c.Cliente.RazonSocial = *clienteRazon
		}
	}
	return c, nil
}

func (r *Comprobante) GetByIdempotencyKey(
	ctx context.Context,
	transaction ports.Tx,
	empresaID string,
	key string,
) (*domain.Comprobante, error) {
	tx, err := unwrapTx(transaction)
	if err != nil {
		return nil, err
	}

	c, err := scanComprobante(tx.QueryRow(ctx, `
		SELECT id, empresa_id, tipo, serie, numero, estado,
		       cliente_tipo, cliente_numero, cliente_razon,
		       `+columnasComprobanteExtra+`
		FROM comprobantes
		WHERE empresa_id = $1 AND idempotency_key = $2`,
		empresaID, key,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return loadLineas(ctx, tx, c)
}

// columnasComprobanteExtra son las columnas que scanComprobante lee después
// de los datos del cliente.
const columnasComprobanteExtra = `valor_venta, igv, total, idempotency_key, baja_motivo, creado_en,
		       COALESCE(ref_comprobante_id, ''), nc_motivo, nc_sustento, sunat_codigo, sunat_mensaje`

func (r *Comprobante) Insert(ctx context.Context, transaction ports.Tx, c *domain.Comprobante) error {
	tx, err := unwrapTx(transaction)
	if err != nil {
		return err
	}

	var clienteTipo, clienteNumero, clienteRazon any
	if c.Cliente != nil {
		clienteTipo = c.Cliente.TipoDoc
		clienteNumero = c.Cliente.Numero
		clienteRazon = c.Cliente.RazonSocial
	}
	var creado any
	if !c.CreadoEn.IsZero() {
		creado = c.CreadoEn
	}
	var refID any
	var ncMotivo, ncSustento string
	if c.Referencia != nil {
		refID, ncMotivo, ncSustento = c.Referencia.ComprobanteID, c.Referencia.Motivo, c.Referencia.Sustento
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO comprobantes (
			id, empresa_id, tipo, serie, numero, estado,
			cliente_tipo, cliente_numero, cliente_razon,
			valor_venta, igv, total, idempotency_key, creado_en,
			ref_comprobante_id, nc_motivo, nc_sustento
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, COALESCE($14::timestamptz, now()), $15, $16, $17)`,
		c.ID, c.EmpresaID, c.Tipo, c.Serie, c.Numero, c.Estado,
		clienteTipo, clienteNumero, clienteRazon,
		c.ValorVenta, c.IGV, c.Total, c.IdempotencyKey, creado,
		refID, ncMotivo, ncSustento,
	)
	if err != nil {
		return err
	}

	for _, linea := range c.Lineas {
		_, err = tx.Exec(ctx, `
			INSERT INTO comprobante_lineas (
				comprobante_id, producto_id, codigo, descripcion, unidad,
				cantidad, precio_unit, afectacion, valor_venta, igv, total, ref_linea_id
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, 0))`,
			c.ID, linea.ProductoID, linea.Codigo, linea.Descripcion, unidadOPorDefecto(linea.Unidad),
			linea.Cantidad, linea.PrecioUnit, linea.Afectacion, linea.ValorVenta, linea.IGV, linea.Total,
			linea.RefLineaID,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *ComprobanteQuery) LatestEnvioJob(
	ctx context.Context,
	comprobanteID string,
) (estado, ultimoError string, ok bool, err error) {
	err = r.pool.QueryRow(ctx, `
		SELECT estado, ultimo_error FROM outbox_envios
		WHERE comprobante_id = $1 AND tipo_trabajo = $2
		ORDER BY id DESC
		LIMIT 1`,
		comprobanteID, ports.TipoTrabajoEnvioComprobante,
	).Scan(&estado, &ultimoError)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("ultimo envio outbox: %w", err)
	}
	return estado, ultimoError, true, nil
}

func (r *Comprobante) MarcarPendienteBaja(
	ctx context.Context,
	transaction ports.Tx,
	empresaID, id, motivo string,
) error {
	tx, err := unwrapTx(transaction)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE comprobantes
		SET estado = $4, baja_motivo = $3
		WHERE id = $1 AND empresa_id = $2`,
		id, empresaID, motivo, domain.EstadoPendienteBaja,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("marcar pendiente baja: %q no encontrado", id)
	}
	return nil
}

func (r *Comprobante) PonerEstadoPendiente(ctx context.Context, transaction ports.Tx, id string) error {
	tx, err := unwrapTx(transaction)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE comprobantes SET estado = $2 WHERE id = $1`,
		id, domain.EstadoPendiente,
	)
	return err
}

// unidadOPorDefecto evita guardar una unidad vacía (la columna es NOT NULL y
// el UBL necesita un unitCode); "NIU" = unidad.
func unidadOPorDefecto(u string) string {
	if strings.TrimSpace(u) == "" {
		return "NIU"
	}
	return u
}
