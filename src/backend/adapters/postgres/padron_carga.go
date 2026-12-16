package postgres

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/padron"
)

// ErrPadronOcupado: ya hay una actualización del padrón en curso.
var ErrPadronOcupado = errors.New("ya hay una actualización del padrón en curso")

// llavePadron es el candado de Postgres que impide dos cargas a la vez aunque
// haya varias instancias de la API.
const llavePadron int64 = 7_212_026

// TareaPadron describe la última actualización del padrón pedida desde la web.
type TareaPadron struct {
	Estado      string     `json:"estado"` // inactivo | descargando | importando | listo | error
	Origen      string     `json:"origen,omitempty"`
	Archivo     string     `json:"archivo,omitempty"`
	Usuario     string     `json:"usuario,omitempty"`
	IniciadoEn  *time.Time `json:"iniciado_en,omitempty"`
	TerminadoEn *time.Time `json:"terminado_en,omitempty"`
	Bytes       int64      `json:"bytes"`
	BytesTotal  int64      `json:"bytes_total"`
	Registros   int64      `json:"registros"`
	Error       string     `json:"error,omitempty"`
}

// PadronCarga actualiza el padrón en segundo plano: descargándolo de SUNAT o
// desde un archivo subido. Una sola carga a la vez.
type PadronCarga struct {
	pool *pgxpool.Pool
	// URL de descarga; en pruebas apunta a un servidor falso.
	URL    string
	Client *http.Client
	// AlTerminar se llama tras una importación correcta (p. ej. para refrescar cachés).
	AlTerminar func()

	mu        sync.Mutex
	tarea     TareaPadron
	bytes     atomic.Int64
	registros atomic.Int64
}

func NewPadronCarga(pool *pgxpool.Pool) *PadronCarga {
	return &PadronCarga{
		pool:   pool,
		URL:    padron.URLOficial,
		Client: &http.Client{Timeout: 45 * time.Minute},
		tarea:  TareaPadron{Estado: "inactivo"},
	}
}

func (p *PadronCarga) Estado() TareaPadron {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.tarea
	t.Bytes = p.bytes.Load()
	t.Registros = p.registros.Load()
	return t
}

func (p *PadronCarga) enCurso() bool {
	return p.tarea.Estado == "descargando" || p.tarea.Estado == "importando"
}

func (p *PadronCarga) empezar(origen, archivo, usuario, estado string, total int64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.enCurso() {
		return ErrPadronOcupado
	}
	ahora := time.Now().UTC()
	p.tarea = TareaPadron{Estado: estado, Origen: origen, Archivo: archivo, Usuario: usuario, IniciadoEn: &ahora, BytesTotal: total}
	p.bytes.Store(0)
	p.registros.Store(0)
	return nil
}

func (p *PadronCarga) fase(estado string, total int64) {
	p.mu.Lock()
	p.tarea.Estado = estado
	if total > 0 {
		p.tarea.BytesTotal = total
	}
	p.mu.Unlock()
}

func (p *PadronCarga) terminar(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ahora := time.Now().UTC()
	p.tarea.TerminadoEn = &ahora
	if err != nil {
		p.tarea.Estado = "error"
		p.tarea.Error = err.Error()
		log.Printf("padron: %v", err)
		return
	}
	p.tarea.Estado = "listo"
	log.Printf("padron: %d contribuyentes importados (%s)", p.registros.Load(), p.tarea.Origen)
}

// DescargarDeSunat inicia la descarga del padrón oficial y su importación.
func (p *PadronCarga) DescargarDeSunat(usuario string) error {
	if err := p.empezar("sunat", "padron_reducido_ruc.zip", usuario, "descargando", 0); err != nil {
		return err
	}
	go func() {
		ruta, err := p.descargar(context.Background())
		if err != nil {
			p.terminar(err)
			return
		}
		defer os.Remove(ruta)
		p.terminar(p.importar(ruta))
	}()
	return nil
}

// ImportarArchivo toma un archivo ya guardado (ZIP o TXT) y lo importa; lo
// borra al terminar.
func (p *PadronCarga) ImportarArchivo(ruta, nombre, usuario string) error {
	info, err := os.Stat(ruta)
	if err != nil {
		return err
	}
	if err := p.empezar("archivo", nombre, usuario, "importando", info.Size()); err != nil {
		return err
	}
	p.bytes.Store(info.Size())
	go func() {
		defer os.Remove(ruta)
		p.terminar(p.importar(ruta))
	}()
	return nil
}

// Ocupado indica si se puede aceptar una subida (para no guardar un archivo
// grande que luego se rechazaría).
func (p *PadronCarga) Ocupado() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.enCurso()
}

type contador struct {
	w io.Writer
	n *atomic.Int64
}

func (c contador) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	c.n.Add(int64(n))
	return n, err
}

func (p *PadronCarga) descargar(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL, nil)
	if err != nil {
		return "", err
	}
	res, err := p.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("no se pudo descargar el padrón de SUNAT: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("SUNAT respondió HTTP %d al descargar el padrón", res.StatusCode)
	}
	p.fase("descargando", res.ContentLength)
	f, err := os.CreateTemp("", "padron_reducido_ruc-*.zip")
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(contador{f, &p.bytes}, res.Body); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", fmt.Errorf("descarga del padrón interrumpida: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func (p *PadronCarga) importar(ruta string) error {
	p.fase("importando", 0)
	ctx := context.Background()
	conn, err := p.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var ok bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, llavePadron).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrPadronOcupado
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, llavePadron) //nolint:errcheck

	_, err = ImportarPadron(ctx, p.pool, func(fn func(padron.Registro) error) (int, error) {
		return padron.Leer(ruta, func(r padron.Registro) error {
			p.registros.Add(1)
			return fn(r)
		})
	})
	if err == nil && p.AlTerminar != nil {
		p.AlTerminar()
	}
	return err
}
