package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
)

// DatosPersonalesRepository atiende los derechos ARCO (Ley 29733) sobre los
// clientes de una empresa: acceso (exportar) y cancelación (anonimizar).
type DatosPersonalesRepository struct {
	pool *pgxpool.Pool
}

func NewDatosPersonalesRepository(pool *pgxpool.Pool) *DatosPersonalesRepository {
	return &DatosPersonalesRepository{pool: pool}
}

// ComprobanteTitular resume un comprobante emitido al titular de los datos.
type ComprobanteTitular struct {
	Tipo     string          `json:"tipo"`
	Serie    string          `json:"serie"`
	Numero   int64           `json:"numero"`
	Estado   string          `json:"estado"`
	Total    decimal.Decimal `json:"total"`
	Razon    string          `json:"nombre_en_comprobante"`
	CreadoEn time.Time       `json:"emitido_en"`
}

// ExportacionDatos es lo que se entrega al titular que ejerce su derecho de acceso.
type ExportacionDatos struct {
	Cliente      gestiondomain.Cliente `json:"cliente"`
	Comprobantes []ComprobanteTitular  `json:"comprobantes"`
	GeneradoEn   time.Time             `json:"generado_en"`
}

func (r *DatosPersonalesRepository) Exportar(ctx context.Context, empresaID, clienteID string) (ExportacionDatos, error) {
	cliente, err := scanCliente(r.pool.QueryRow(ctx, `
		SELECT id, empresa_id, tipo_doc, numero, razon_social, direccion, correo, activo, creado_en, actualizado_en
		FROM clientes WHERE empresa_id = $1 AND id = $2`, empresaID, clienteID))
	if err != nil {
		return ExportacionDatos{}, mapGestionError("obtener cliente", err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT tipo, serie, numero, estado, total, COALESCE(cliente_razon, ''), creado_en
		FROM comprobantes
		WHERE empresa_id = $1 AND cliente_tipo = $2 AND cliente_numero = $3
		ORDER BY creado_en`, empresaID, cliente.TipoDoc, cliente.Numero)
	if err != nil {
		return ExportacionDatos{}, fmt.Errorf("comprobantes del titular: %w", err)
	}
	comprobantes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ComprobanteTitular, error) {
		var c ComprobanteTitular
		err := row.Scan(&c.Tipo, &c.Serie, &c.Numero, &c.Estado, &c.Total, &c.Razon, &c.CreadoEn)
		return c, err
	})
	if err != nil {
		return ExportacionDatos{}, fmt.Errorf("comprobantes del titular: %w", err)
	}
	return ExportacionDatos{Cliente: cliente, Comprobantes: comprobantes, GeneradoEn: time.Now().UTC()}, nil
}

// Anonimizar borra del maestro de clientes los datos del titular. Los
// comprobantes ya emitidos no se tocan: la ley tributaria obliga a conservarlos
// (art. 87 del Código Tributario) y Ley 29733 art. 14 lo permite. Devuelve
// cuántos comprobantes conservan sus datos por esa obligación.
func (r *DatosPersonalesRepository) Anonimizar(ctx context.Context, empresaID, clienteID string) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var tipo, numero string
	err = tx.QueryRow(ctx, `
		SELECT tipo_doc, numero FROM clientes
		WHERE empresa_id = $1 AND id = $2 FOR UPDATE`, empresaID, clienteID).Scan(&tipo, &numero)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, gestiondomain.ErrNoEncontrado
	}
	if err != nil {
		return 0, fmt.Errorf("obtener cliente: %w", err)
	}
	var retenidos int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM comprobantes
		WHERE empresa_id = $1 AND cliente_tipo = $2 AND cliente_numero = $3`,
		empresaID, tipo, numero).Scan(&retenidos); err != nil {
		return 0, fmt.Errorf("contar comprobantes: %w", err)
	}
	// El número se reemplaza por un valor único que no identifica a nadie.
	if _, err := tx.Exec(ctx, `
		UPDATE clientes
		SET numero = 'ANON-' || left(md5(id), 12), razon_social = 'TITULAR ANONIMIZADO',
		    direccion = '', correo = '', activo = false, actualizado_en = now()
		WHERE empresa_id = $1 AND id = $2`, empresaID, clienteID); err != nil {
		return 0, fmt.Errorf("anonimizar cliente: %w", err)
	}
	return retenidos, tx.Commit(ctx)
}
