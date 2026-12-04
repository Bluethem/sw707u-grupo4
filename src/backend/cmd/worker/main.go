package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/firma"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres/migrate"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/storage"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat"
	factapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/app"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		log.Printf("worker: %v", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("postgres ping: %w", err)
	}
	if cfg.MigrateOnStart {
		if err := migrate.Up(ctx, pool); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}

	sel, err := sunat.NewFromConfig(cfg)
	if err != nil {
		return fmt.Errorf("sunat: %w", err)
	}

	// Misma firma que la API: si el XML no está en el storage, el worker lo
	// regenera desde la base de datos en vez de enviar un documento inválido.
	firmaPort, firmaMode, err := firma.NewFromPaths(cfg.SunatCertPath, cfg.SunatCertPassword)
	if err != nil {
		return fmt.Errorf("firma: %w", err)
	}
	blobs := storage.NewFS(cfg.BlobDir)
	empresas := postgres.NewEmpresaRepository(pool)
	documentos := &factapp.Documentos{
		Query:   postgres.NewComprobanteQuery(pool),
		Storage: blobs,
		Firma:   firmaPort,
		Empresa: func(ctx context.Context, empresaID string) (string, string, error) {
			e, err := empresas.Obtener(ctx, empresaID)
			if err != nil {
				return "", "", err
			}
			return e.RUC, e.RazonSocial, nil
		},
	}

	procesador := &factapp.ProcesadorEnvio{
		Outbox:       postgres.NewOutboxConsumer(pool),
		Comprobantes: postgres.NewComprobanteQuery(pool),
		Resumenes:    postgres.NewResumenRepository(pool),
		Storage:      blobs,
		Documentos:   documentos,
		Sunat:        sel.Gateway,
		BatchSize:    cfg.WorkerBatchSize,
		MaxIntentos:  cfg.WorkerMaxIntentos,
		BackoffBase:  cfg.WorkerBackoffBase,
	}

	runCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("worker started (poll=%s batch=%d max_intentos=%d %s firma=%s)",
		cfg.WorkerPollInterval, cfg.WorkerBatchSize, cfg.WorkerMaxIntentos, sunat.MustExplain(sel), firmaMode)

	for {
		if runCtx.Err() != nil {
			break
		}
		if err := procesador.RunOnce(runCtx); err != nil {
			log.Printf("worker run once: %v", err)
		}
		select {
		case <-runCtx.Done():
			log.Println("worker shutting down")
			return nil
		case <-time.After(cfg.WorkerPollInterval):
		}
	}
	return nil
}
