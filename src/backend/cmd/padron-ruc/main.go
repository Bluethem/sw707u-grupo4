// Command padron-ruc importa el padrón reducido del RUC de SUNAT a la tabla
// padron_ruc, con la que se verifican los RUC de las solicitudes de acceso.
//
//	go run ./cmd/padron-ruc -archivo padron_reducido_ruc.zip
//	go run ./cmd/padron-ruc -descargar   # baja el ZIP oficial de SUNAT (~350 MB)
//
// SUNAT lo actualiza a diario; conviene programarlo (por ejemplo, cada noche).
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/padron"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres/migrate"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("padron-ruc: %v", err)
	}
}

func run() error {
	archivo := flag.String("archivo", "", "ZIP o TXT del padrón reducido ya descargado")
	descargar := flag.Bool("descargar", false, "descargar el padrón oficial desde "+padron.URLOficial)
	flag.Parse()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return fmt.Errorf("DATABASE_URL es requerido")
	}
	ctx := context.Background()

	if *descargar {
		ruta, err := bajar(ctx)
		if err != nil {
			return err
		}
		defer os.Remove(ruta)
		*archivo = ruta
	}
	if *archivo == "" {
		return fmt.Errorf("indique -archivo o -descargar")
	}

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := migrate.Up(ctx, pool); err != nil {
		return fmt.Errorf("migrar: %w", err)
	}

	inicio := time.Now()
	n, err := postgres.ImportarPadron(ctx, pool, func(fn func(padron.Registro) error) (int, error) {
		return padron.Leer(*archivo, fn)
	})
	if err != nil {
		return err
	}
	log.Printf("padron-ruc: %d contribuyentes importados en %s", n, time.Since(inicio).Round(time.Second))
	return nil
}

func bajar(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, padron.URLOficial, nil)
	if err != nil {
		return "", err
	}
	res, err := (&http.Client{Timeout: 30 * time.Minute}).Do(req)
	if err != nil {
		return "", fmt.Errorf("descargar padron: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("descargar padron: HTTP %d", res.StatusCode)
	}
	f, err := os.CreateTemp("", "padron_reducido_ruc-*.zip")
	if err != nil {
		return "", err
	}
	defer f.Close()
	log.Printf("padron-ruc: descargando %s …", padron.URLOficial)
	n, err := io.Copy(f, res.Body)
	if err != nil {
		os.Remove(f.Name())
		return "", fmt.Errorf("descargar padron: %w", err)
	}
	log.Printf("padron-ruc: %d MB en %s", n>>20, filepath.Base(f.Name()))
	return f.Name(), nil
}
