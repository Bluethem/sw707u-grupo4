package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// TributarioRepository guarda el catálogo de regímenes, el cronograma de
// vencimientos y los periodos tributarios de cada empresa, y calcula las
// ventas de un periodo a partir de los comprobantes.
type TributarioRepository struct {
	pool *pgxpool.Pool
}

func NewTributarioRepository(pool *pgxpool.Pool) *TributarioRepository {
	return &TributarioRepository{pool: pool}
}

var ErrRegimenNoEncontrado = errors.New("regimen no encontrado")

const columnasRegimen = `codigo, nombre, descripcion, permite_factura, declara_igv, tasa_renta,
	tasa_renta_exceso, tope_uit_anual, cuota1, tope1, cuota2, tope2, habilitado, orden`

func scanRegimen(row rowScanner) (domain.Regimen, error) {
	var r domain.Regimen
	err := row.Scan(&r.Codigo, &r.Nombre, &r.Descripcion, &r.PermiteFactura, &r.DeclaraIGV, &r.TasaRenta,
		&r.TasaRentaExceso, &r.TopeUITAnual, &r.Cuota1, &r.Tope1, &r.Cuota2, &r.Tope2, &r.Habilitado, &r.Orden)
	return r, err
}

func (t *TributarioRepository) Regimenes(ctx context.Context) ([]domain.Regimen, error) {
	rows, err := t.pool.Query(ctx, `SELECT `+columnasRegimen+` FROM regimenes_tributarios ORDER BY orden, codigo`)
	if err != nil {
		return nil, fmt.Errorf("listar regimenes: %w", err)
	}
	defer rows.Close()
	out := []domain.Regimen{}
	for rows.Next() {
		r, err := scanRegimen(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (t *TributarioRepository) Regimen(ctx context.Context, codigo string) (*domain.Regimen, error) {
	r, err := scanRegimen(t.pool.QueryRow(ctx, `SELECT `+columnasRegimen+` FROM regimenes_tributarios WHERE codigo = $1`, codigo))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRegimenNoEncontrado
	}
	if err != nil {
		return nil, fmt.Errorf("obtener regimen: %w", err)
	}
	return &r, nil
}

// ActualizarRegimen cambia los datos editables (el código y las reglas que
// dependen de él no cambian).
func (t *TributarioRepository) ActualizarRegimen(ctx context.Context, r domain.Regimen, usuario string) error {
	tag, err := t.pool.Exec(ctx, `
		UPDATE regimenes_tributarios
		SET nombre = $2, descripcion = $3, tasa_renta = $4, tasa_renta_exceso = $5, tope_uit_anual = $6,
		    cuota1 = $7, tope1 = $8, cuota2 = $9, tope2 = $10, habilitado = $11,
		    actualizado_en = now(), actualizado_por = $12
		WHERE codigo = $1`,
		r.Codigo, r.Nombre, r.Descripcion, r.TasaRenta, r.TasaRentaExceso, r.TopeUITAnual,
		r.Cuota1, r.Tope1, r.Cuota2, r.Tope2, r.Habilitado, usuario)
	if err != nil {
		return fmt.Errorf("actualizar regimen: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrRegimenNoEncontrado
	}
	return nil
}

// RegimenDeEmpresa devuelve el régimen configurado (nil si no tiene).
func (t *TributarioRepository) RegimenDeEmpresa(ctx context.Context, empresaID string) (*domain.Regimen, error) {
	var codigo string
	if err := t.pool.QueryRow(ctx, `SELECT regimen FROM empresas WHERE id = $1`, empresaID).Scan(&codigo); err != nil {
		return nil, fmt.Errorf("regimen de empresa: %w", err)
	}
	if codigo == "" {
		return nil, nil
	}
	r, err := t.Regimen(ctx, codigo)
	if errors.Is(err, ErrRegimenNoEncontrado) {
		return nil, nil
	}
	return r, err
}

// DigitoRUC devuelve el último dígito del RUC de la empresa (-1 si no tiene).
func (t *TributarioRepository) DigitoRUC(ctx context.Context, empresaID string) int {
	var ruc string
	if err := t.pool.QueryRow(ctx, `SELECT ruc FROM empresas WHERE id = $1`, empresaID).Scan(&ruc); err != nil || len(ruc) != 11 {
		return -1
	}
	return int(ruc[10] - '0')
}

// PermiteFactura: falso solo si el régimen de la empresa no admite facturas
// (Nuevo RUS). Sin régimen configurado no se bloquea.
func (t *TributarioRepository) PermiteFactura(ctx context.Context, empresaID string) (bool, error) {
	var permite bool
	err := t.pool.QueryRow(ctx, `
		SELECT COALESCE(r.permite_factura, true)
		FROM empresas e LEFT JOIN regimenes_tributarios r ON r.codigo = e.regimen
		WHERE e.id = $1`, empresaID).Scan(&permite)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("regimen permite factura: %w", err)
	}
	return permite, nil
}

// ----------------------------------------------------------- cronograma

type VencimientoFila struct {
	Periodo string    `json:"periodo"`
	Digito  int       `json:"digito"`
	Vence   time.Time `json:"-"`
}

// Cronograma devuelve las fechas de los periodos del año.
func (t *TributarioRepository) Cronograma(ctx context.Context, anio int) ([]VencimientoFila, error) {
	rows, err := t.pool.Query(ctx, `
		SELECT periodo, digito, vence FROM cronograma_vencimientos
		WHERE periodo LIKE $1 ORDER BY periodo, digito`, fmt.Sprintf("%04d-%%", anio))
	if err != nil {
		return nil, fmt.Errorf("cronograma: %w", err)
	}
	defer rows.Close()
	out := []VencimientoFila{}
	for rows.Next() {
		var f VencimientoFila
		if err := rows.Scan(&f.Periodo, &f.Digito, &f.Vence); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// GuardarCronograma reemplaza las fechas de los periodos del año indicado.
func (t *TributarioRepository) GuardarCronograma(ctx context.Context, anio int, filas []VencimientoFila, usuario string) error {
	tx, err := t.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM cronograma_vencimientos WHERE periodo LIKE $1`, fmt.Sprintf("%04d-%%", anio)); err != nil {
		return fmt.Errorf("limpiar cronograma: %w", err)
	}
	for _, f := range filas {
		if _, err := tx.Exec(ctx, `
			INSERT INTO cronograma_vencimientos (periodo, digito, vence, actualizado_por)
			VALUES ($1, $2, $3, $4)`, f.Periodo, f.Digito, f.Vence, usuario); err != nil {
			return fmt.Errorf("guardar vencimiento %s/%d: %w", f.Periodo, f.Digito, err)
		}
	}
	return tx.Commit(ctx)
}

// Vencimiento devuelve la fecha de vencimiento de un periodo para un dígito
// (nil si el superadmin no la cargó).
func (t *TributarioRepository) Vencimiento(ctx context.Context, periodo string, digito int) (*time.Time, error) {
	var vence time.Time
	err := t.pool.QueryRow(ctx, `SELECT vence FROM cronograma_vencimientos WHERE periodo = $1 AND digito = $2`,
		periodo, digito).Scan(&vence)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("vencimiento: %w", err)
	}
	return &vence, nil
}

// PeriodosConCronograma cuenta cuántos periodos del año tienen fechas.
func (t *TributarioRepository) PeriodosConCronograma(ctx context.Context, anio int) (int, error) {
	var n int
	err := t.pool.QueryRow(ctx, `SELECT count(DISTINCT periodo) FROM cronograma_vencimientos WHERE periodo LIKE $1`,
		fmt.Sprintf("%04d-%%", anio)).Scan(&n)
	return n, err
}

// ----------------------------------------------------------- periodos

// zonaLima: los periodos son meses calendario en hora de Perú (UTC-5).
var zonaLima = time.FixedZone("PET", -5*60*60)

// RangoPeriodo convierte "AAAA-MM" en [inicio, fin) en hora de Perú.
func RangoPeriodo(periodo string) (time.Time, time.Time, error) {
	inicio, err := time.ParseInLocation("2006-01", periodo, zonaLima)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("periodo invalido %q (use AAAA-MM)", periodo)
	}
	return inicio, inicio.AddDate(0, 1, 0), nil
}

// VentasMes resume las ventas de un periodo. Las notas de crédito restan; los
// comprobantes anulados o rechazados no suman.
type VentasMes struct {
	Periodo    string               `json:"periodo"`
	Ventas     domain.VentasPeriodo `json:"-"`
	Emitidos   int                  `json:"emitidos"`
	Notas      int                  `json:"notas_credito"`
	Anulados   int                  `json:"anulados"`
	Rechazados int                  `json:"rechazados"`
	Pendientes int                  `json:"pendientes"`
}

const estadosVigentes = `('ACEPTADO', 'OBSERVADO', 'PENDIENTE', 'ENVIADO')`

// VentasPorMes devuelve los periodos de [desde, hasta) con movimiento.
func (t *TributarioRepository) VentasPorMes(ctx context.Context, empresaID string, desde, hasta time.Time) ([]VentasMes, error) {
	rows, err := t.pool.Query(ctx, `
		WITH c AS (
			SELECT id, tipo, estado, to_char(creado_en AT TIME ZONE 'America/Lima', 'YYYY-MM') AS periodo,
			       CASE WHEN tipo = 'nota_credito' THEN -1 ELSE 1 END AS signo
			FROM comprobantes
			WHERE empresa_id = $1 AND creado_en >= $2 AND creado_en < $3
		), montos AS (
			SELECT c.periodo,
			       sum(CASE WHEN l.afectacion = 'gravado' THEN c.signo * l.valor_venta ELSE 0 END) AS gravadas,
			       sum(CASE WHEN l.afectacion = 'exonerado' THEN c.signo * l.valor_venta ELSE 0 END) AS exoneradas,
			       sum(CASE WHEN l.afectacion = 'inafecto' THEN c.signo * l.valor_venta ELSE 0 END) AS inafectas,
			       sum(c.signo * l.igv) AS igv,
			       sum(c.signo * l.total) AS total
			FROM c JOIN comprobante_lineas l ON l.comprobante_id = c.id
			WHERE c.estado IN `+estadosVigentes+`
			GROUP BY c.periodo
		), cuentas AS (
			SELECT periodo,
			       count(*) FILTER (WHERE tipo <> 'nota_credito' AND estado IN `+estadosVigentes+`) AS emitidos,
			       count(*) FILTER (WHERE tipo = 'nota_credito' AND estado IN `+estadosVigentes+`) AS notas,
			       count(*) FILTER (WHERE estado IN ('ANULADA', 'PENDIENTE_BAJA')) AS anulados,
			       count(*) FILTER (WHERE estado = 'RECHAZADO') AS rechazados,
			       count(*) FILTER (WHERE estado IN ('PENDIENTE', 'ENVIADO')) AS pendientes
			FROM c GROUP BY periodo
		)
		SELECT k.periodo, COALESCE(m.gravadas, 0), COALESCE(m.exoneradas, 0), COALESCE(m.inafectas, 0),
		       COALESCE(m.igv, 0), COALESCE(m.total, 0),
		       k.emitidos, k.notas, k.anulados, k.rechazados, k.pendientes
		FROM cuentas k LEFT JOIN montos m ON m.periodo = k.periodo
		ORDER BY k.periodo`,
		empresaID, desde, hasta)
	if err != nil {
		return nil, fmt.Errorf("ventas por mes: %w", err)
	}
	defer rows.Close()
	out := []VentasMes{}
	for rows.Next() {
		var v VentasMes
		if err := rows.Scan(&v.Periodo, &v.Ventas.Gravadas, &v.Ventas.Exoneradas, &v.Ventas.Inafectas,
			&v.Ventas.IGV, &v.Ventas.Total, &v.Emitidos, &v.Notas, &v.Anulados, &v.Rechazados, &v.Pendientes); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// PeriodoTributario es el estado que el administrador o su contador guardan
// para un mes.
type PeriodoTributario struct {
	IGVCompras *decimal.Decimal
	Notas      string
	Cerrado    bool
	CerradoEn  *time.Time
	CerradoPor string
}

func (t *TributarioRepository) Periodos(ctx context.Context, empresaID string, anio int) (map[string]PeriodoTributario, error) {
	rows, err := t.pool.Query(ctx, `
		SELECT periodo, igv_compras, notas, cerrado, cerrado_en, COALESCE(cerrado_por, '')
		FROM periodos_tributarios WHERE empresa_id = $1 AND periodo LIKE $2`,
		empresaID, fmt.Sprintf("%04d-%%", anio))
	if err != nil {
		return nil, fmt.Errorf("periodos: %w", err)
	}
	defer rows.Close()
	out := map[string]PeriodoTributario{}
	for rows.Next() {
		var periodo string
		var p PeriodoTributario
		if err := rows.Scan(&periodo, &p.IGVCompras, &p.Notas, &p.Cerrado, &p.CerradoEn, &p.CerradoPor); err != nil {
			return nil, err
		}
		out[periodo] = p
	}
	return out, rows.Err()
}

func (t *TributarioRepository) Periodo(ctx context.Context, empresaID, periodo string) (PeriodoTributario, error) {
	var p PeriodoTributario
	err := t.pool.QueryRow(ctx, `
		SELECT igv_compras, notas, cerrado, cerrado_en, COALESCE(cerrado_por, '')
		FROM periodos_tributarios WHERE empresa_id = $1 AND periodo = $2`,
		empresaID, periodo).Scan(&p.IGVCompras, &p.Notas, &p.Cerrado, &p.CerradoEn, &p.CerradoPor)
	if errors.Is(err, pgx.ErrNoRows) {
		return PeriodoTributario{}, nil
	}
	if err != nil {
		return p, fmt.Errorf("periodo: %w", err)
	}
	return p, nil
}

var ErrPeriodoCerrado = errors.New("el periodo está cerrado; reábralo para cambiarlo")

// GuardarPeriodo guarda el IGV de compras y las notas (no en periodos cerrados).
func (t *TributarioRepository) GuardarPeriodo(ctx context.Context, empresaID, periodo string, igvCompras *decimal.Decimal, notas string) error {
	tag, err := t.pool.Exec(ctx, `
		INSERT INTO periodos_tributarios (empresa_id, periodo, igv_compras, notas)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (empresa_id, periodo) DO UPDATE
		SET igv_compras = EXCLUDED.igv_compras, notas = EXCLUDED.notas, actualizado_en = now()
		WHERE NOT periodos_tributarios.cerrado`,
		empresaID, periodo, igvCompras, notas)
	if err != nil {
		return fmt.Errorf("guardar periodo: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrPeriodoCerrado
	}
	return nil
}

// CerrarPeriodo marca (o desmarca) el mes como declarado.
func (t *TributarioRepository) CerrarPeriodo(ctx context.Context, empresaID, periodo string, cerrado bool, usuario string) error {
	_, err := t.pool.Exec(ctx, `
		INSERT INTO periodos_tributarios (empresa_id, periodo, cerrado, cerrado_en, cerrado_por)
		VALUES ($1, $2, $3, CASE WHEN $3 THEN now() END, CASE WHEN $3 THEN $4 END)
		ON CONFLICT (empresa_id, periodo) DO UPDATE
		SET cerrado = $3, cerrado_en = CASE WHEN $3 THEN now() END,
		    cerrado_por = CASE WHEN $3 THEN $4 END, actualizado_en = now()`,
		empresaID, periodo, cerrado, usuario)
	if err != nil {
		return fmt.Errorf("cerrar periodo: %w", err)
	}
	return nil
}

// ----------------------------------------------------------- registro de ventas

// FilaRegistroVentas es un comprobante en el registro de ventas. Las notas
// de crédito van en negativo y los anulados en cero.
type FilaRegistroVentas struct {
	Periodo     string
	Fecha       time.Time
	TipoCP      string
	Serie       string
	Numero      int64
	ClienteTipo string
	ClienteNum  string
	ClienteNom  string
	Gravada     decimal.Decimal
	Exonerada   decimal.Decimal
	Inafecta    decimal.Decimal
	IGV         decimal.Decimal
	Total       decimal.Decimal
	Estado      string
	RefTipoCP   string
	RefSerie    string
	RefNumero   int64
	Motivo      string
}

func (t *TributarioRepository) RegistroVentas(ctx context.Context, empresaID string, desde, hasta time.Time) ([]FilaRegistroVentas, error) {
	rows, err := t.pool.Query(ctx, `
		SELECT to_char(c.creado_en AT TIME ZONE 'America/Lima', 'YYYY-MM'), c.creado_en,
		       c.tipo, c.serie, c.numero, COALESCE(c.cliente_tipo, ''), COALESCE(c.cliente_numero, ''),
		       COALESCE(c.cliente_razon, ''),
		       COALESCE(m.gravada, 0), COALESCE(m.exonerada, 0), COALESCE(m.inafecta, 0), COALESCE(m.igv, 0), COALESCE(m.total, 0),
		       c.estado, COALESCE(r.tipo, ''), COALESCE(r.serie, ''), COALESCE(r.numero, 0), c.nc_motivo
		FROM comprobantes c
		LEFT JOIN comprobantes r ON r.id = c.ref_comprobante_id
		LEFT JOIN LATERAL (
			SELECT s * sum(CASE WHEN l.afectacion = 'gravado' THEN l.valor_venta ELSE 0 END) AS gravada,
			       s * sum(CASE WHEN l.afectacion = 'exonerado' THEN l.valor_venta ELSE 0 END) AS exonerada,
			       s * sum(CASE WHEN l.afectacion = 'inafecto' THEN l.valor_venta ELSE 0 END) AS inafecta,
			       s * sum(l.igv) AS igv, s * sum(l.total) AS total
			FROM comprobante_lineas l,
			     LATERAL (SELECT CASE WHEN c.tipo = 'nota_credito' THEN -1 ELSE 1 END AS s) x
			WHERE l.comprobante_id = c.id AND c.estado IN `+estadosVigentes+`
			GROUP BY s
		) m ON true
		WHERE c.empresa_id = $1 AND c.creado_en >= $2 AND c.creado_en < $3 AND c.estado <> 'RECHAZADO'
		ORDER BY c.creado_en, c.serie, c.numero`,
		empresaID, desde, hasta)
	if err != nil {
		return nil, fmt.Errorf("registro de ventas: %w", err)
	}
	defer rows.Close()
	out := []FilaRegistroVentas{}
	for rows.Next() {
		var f FilaRegistroVentas
		var tipo, refTipo string
		if err := rows.Scan(&f.Periodo, &f.Fecha, &tipo, &f.Serie, &f.Numero, &f.ClienteTipo, &f.ClienteNum,
			&f.ClienteNom, &f.Gravada, &f.Exonerada, &f.Inafecta, &f.IGV, &f.Total,
			&f.Estado, &refTipo, &f.RefSerie, &f.RefNumero, &f.Motivo); err != nil {
			return nil, err
		}
		f.TipoCP, f.RefTipoCP = codigoTipoCP(tipo), codigoTipoCP(refTipo)
		out = append(out, f)
	}
	return out, rows.Err()
}

// codigoTipoCP traduce el tipo interno al catálogo 01 de SUNAT.
func codigoTipoCP(tipo string) string {
	switch domain.TipoComprobante(tipo) {
	case domain.TipoFactura:
		return "01"
	case domain.TipoBoleta:
		return "03"
	case domain.TipoNotaCredito:
		return "07"
	}
	return ""
}
