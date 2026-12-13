package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/padron"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PadronRUC consulta la copia local del padrón reducido del RUC de SUNAT
// (tabla padron_ruc, cargada con cmd/padron-ruc).
type PadronRUC struct {
	pool *pgxpool.Pool

	mu         sync.Mutex
	cargado    bool
	revisado   time.Time
	fechaCarga time.Time
}

func NewPadronRUC(pool *pgxpool.Pool) *PadronRUC {
	return &PadronRUC{pool: pool}
}

func (p *PadronRUC) Consultar(ctx context.Context, ruc string) (plataformadomain.VerificacionRUC, error) {
	cargado, fecha, err := p.estado(ctx)
	if err != nil {
		return plataformadomain.VerificacionRUC{}, err
	}
	if !cargado {
		return plataformadomain.VerificacionRUC{}, plataformadomain.ErrPadronNoDisponible
	}
	v := plataformadomain.VerificacionRUC{Fuente: "padron_sunat", PadronFecha: fecha}
	err = p.pool.QueryRow(ctx, `
		SELECT razon_social, estado, condicion, direccion
		FROM padron_ruc WHERE ruc = $1`, strings.TrimSpace(ruc),
	).Scan(&v.RazonSocial, &v.Estado, &v.Condicion, &v.Direccion)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, nil
	}
	if err != nil {
		return plataformadomain.VerificacionRUC{}, fmt.Errorf("consultar padron ruc: %w", err)
	}
	v.Encontrado = true
	return v, nil
}

// estado indica si hay padrón cargado; se revisa como mucho cada 5 minutos.
// Olvidar descarta el estado en caché (tras importar un padrón nuevo).
func (p *PadronRUC) Olvidar() {
	p.mu.Lock()
	p.revisado = time.Time{}
	p.mu.Unlock()
}

func (p *PadronRUC) estado(ctx context.Context) (bool, time.Time, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.revisado.IsZero() && time.Since(p.revisado) < 5*time.Minute {
		return p.cargado, p.fechaCarga, nil
	}
	// Todas las filas de una importación llevan la misma fecha: basta una.
	var fecha *time.Time
	err := p.pool.QueryRow(ctx, `SELECT importado_en FROM padron_ruc LIMIT 1`).Scan(&fecha)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, time.Time{}, fmt.Errorf("estado padron ruc: %w", err)
	}
	p.revisado = time.Now()
	p.cargado = fecha != nil
	if fecha != nil {
		p.fechaCarga = *fecha
	}
	return p.cargado, p.fechaCarga, nil
}

// ImportarPadron reemplaza la tabla padron_ruc con los registros que entrega
// leer. Carga en una tabla aparte y la intercambia en una transacción corta:
// las consultas de RUC siguen funcionando durante la importación.
func ImportarPadron(ctx context.Context, pool *pgxpool.Pool, leer func(func(padron.Registro) error) (int, error)) (int, error) {
	ahora := time.Now().UTC()
	if _, err := pool.Exec(ctx, `
		DROP TABLE IF EXISTS padron_ruc_carga;
		CREATE UNLOGGED TABLE padron_ruc_carga (LIKE padron_ruc INCLUDING DEFAULTS)`); err != nil {
		return 0, fmt.Errorf("preparar carga padron: %w", err)
	}
	columnas := []string{"ruc", "razon_social", "estado", "condicion", "direccion", "ubigeo", "importado_en"}
	const lote = 50_000
	filas := make([][]any, 0, lote)
	volcar := func() error {
		if len(filas) == 0 {
			return nil
		}
		if _, err := pool.CopyFrom(ctx, pgx.Identifier{"padron_ruc_carga"}, columnas, pgx.CopyFromRows(filas)); err != nil {
			return fmt.Errorf("copiar padron: %w", err)
		}
		filas = filas[:0]
		return nil
	}
	n, err := leer(func(r padron.Registro) error {
		filas = append(filas, []any{r.RUC, r.RazonSocial, r.Estado, r.Condicion, r.Direccion, r.Ubigeo, ahora})
		if len(filas) >= lote {
			return volcar()
		}
		return nil
	})
	if err == nil {
		err = volcar()
	}
	if err != nil {
		_, _ = pool.Exec(context.Background(), `DROP TABLE IF EXISTS padron_ruc_carga`)
		return n, err
	}
	if n == 0 {
		_, _ = pool.Exec(context.Background(), `DROP TABLE IF EXISTS padron_ruc_carga`)
		return 0, fmt.Errorf("el padrón no tiene registros: no se reemplaza el actual")
	}

	// Un RUC repetido en el archivo no debe romper la clave primaria.
	if _, err := pool.Exec(ctx, `
		DROP TABLE IF EXISTS padron_ruc_nuevo;
		CREATE TABLE padron_ruc_nuevo AS
		  SELECT DISTINCT ON (ruc) * FROM padron_ruc_carga ORDER BY ruc;
		ALTER TABLE padron_ruc_nuevo ADD CONSTRAINT padron_ruc_nuevo_pkey PRIMARY KEY (ruc);
		DROP TABLE padron_ruc_carga`); err != nil {
		return n, fmt.Errorf("indexar padron: %w", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return n, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `
		DROP TABLE padron_ruc;
		ALTER TABLE padron_ruc_nuevo RENAME TO padron_ruc;
		ALTER TABLE padron_ruc RENAME CONSTRAINT padron_ruc_nuevo_pkey TO padron_ruc_pkey;
		ALTER TABLE padron_ruc ALTER COLUMN importado_en SET DEFAULT now(),
		                       ALTER COLUMN direccion SET DEFAULT '',
		                       ALTER COLUMN ubigeo SET DEFAULT ''`); err != nil {
		return n, fmt.Errorf("activar padron: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return n, err
	}
	return n, nil
}
