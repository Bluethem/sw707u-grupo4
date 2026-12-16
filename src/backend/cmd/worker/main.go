package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/firma"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres/migrate"
	redisadapter "github.com/Bluethem/sw707u-grupo4/src/backend/adapters/redis"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/resend"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/storage"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat"
	factapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/app"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/config"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/secrets"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/webhooks"
	"github.com/jackc/pgx/v5/pgxpool"
	redislib "github.com/redis/go-redis/v9"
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

	var cipher *secrets.Cipher
	if cfg.SecretsMasterKey != "" {
		cipher, err = secrets.NewCipher(cfg.SecretsMasterKey)
		if err != nil {
			return fmt.Errorf("secrets: %w", err)
		}
	} else {
		log.Printf("advertencia: SECRETS_MASTER_KEY no configurada; no se podrán descifrar credenciales por empresa")
	}
	credsRepo := postgres.NewSunatCredencialesRepository(pool, cipher)

	var limiter ports.RateLimiter
	if cfg.RedisURL != "" {
		redisOptions, err := redislib.ParseURL(cfg.RedisURL)
		if err != nil {
			return fmt.Errorf("redis url: %w", err)
		}
		redisClient := redislib.NewClient(redisOptions)
		defer redisClient.Close()
		if err := redisClient.Ping(ctx).Err(); err != nil {
			return fmt.Errorf("redis ping: %w", err)
		}
		limiter = redisadapter.NewRedisLimiter(redisClient)
	} else {
		log.Printf("advertencia: REDIS_URL no configurada; rate limit SUNAT en memoria")
	}

	var firmaFallback ports.FirmaPort
	if firmaMode == "fake" && cfg.SunatAllowFake {
		firmaFallback = firmaPort
	}
	firmaResolver := &firma.TenantResolver{Repo: credsRepo, Fallback: firmaFallback}

	var sunatFallback ports.SunatGateway
	if sel.Mode == "fake" && cfg.SunatAllowFake {
		sunatFallback = sel.Gateway
	}
	sunatResolver := &sunat.TenantResolver{
		Repo:            credsRepo,
		Fallback:        sunatFallback,
		AllowProduction: cfg.SunatAllowProduction,
		GlobalMaxPerMin: cfg.SunatGlobalMaxPerMin,
		Limiter:         limiter,
	}

	var blobs ports.StoragePort
	if cfg.BlobBackend == "postgres" || cfg.BlobBackend == "db" {
		blobs = storage.NewPostgres(pool)
	} else {
		blobs = storage.NewFS(cfg.BlobDir)
	}
	empresas := postgres.NewEmpresaRepository(pool)
	documentos := &factapp.Documentos{
		Query:    postgres.NewComprobanteQuery(pool),
		Storage:  blobs,
		Firma:    firmaPort,
		FirmaFor: firmaResolver,
		Empresa: func(ctx context.Context, empresaID string) (string, string, error) {
			e, err := empresas.Obtener(ctx, empresaID)
			if err != nil {
				return "", "", err
			}
			return e.RUC, e.RazonSocial, nil
		},
	}

	webhookRepo := postgres.NewWebhookRepository(pool)
	webhookSvc := webhooks.NewService(webhookRepo, postgres.NewComprobanteQuery(pool))
	procesador := &factapp.ProcesadorEnvio{
		Outbox:       postgres.NewOutboxConsumer(pool),
		Comprobantes: postgres.NewComprobanteQuery(pool),
		Resumenes:    postgres.NewResumenRepository(pool),
		Bajas:        postgres.NewBajaRepository(pool),
		Storage:      blobs,
		Documentos:   documentos,
		Sunat:        sel.Gateway,
		SunatFor:     sunatResolver,
		Webhooks:     webhookSvc,
		Stock:        postgres.NewStockReposicion(pool),
		BatchSize:    cfg.WorkerBatchSize,
		MaxIntentos:  cfg.WorkerMaxIntentos,
		BackoffBase:  cfg.WorkerBackoffBase,
	}
	webhookProcessor := &webhooks.Processor{
		Repo: webhookRepo, HTTP: &http.Client{Timeout: 10 * time.Second},
		BatchSize: cfg.WorkerBatchSize, MaxIntentos: cfg.WorkerMaxIntentos,
		BackoffBase: cfg.WorkerBackoffBase,
	}

	var emailProcessor *notificaciones.Processor
	if cfg.EmailEnabled {
		emailProcessor = &notificaciones.Processor{
			Outbox:      postgres.NewEmailOutboxRepository(pool),
			Sender:      resend.NewClient(cfg.ResendAPIKey, cfg.EmailFrom, cfg.EmailReplyTo),
			BatchSize:   cfg.WorkerBatchSize,
			MaxIntentos: cfg.EmailMaxIntentos,
			BackoffBase: cfg.EmailBackoffBase,
		}
		log.Printf("email habilitado (from=%s)", cfg.EmailFrom)
	} else {
		log.Printf("email deshabilitado (EMAIL_ENABLED=false)")
	}

	runCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("worker started (poll=%s batch=%d max_intentos=%d %s firma=%s)",
		cfg.WorkerPollInterval, cfg.WorkerBatchSize, cfg.WorkerMaxIntentos, sunat.MustExplain(sel), firmaMode)
	if cfg.WorkerPaused {
		log.Printf("worker pausado por WORKER_PAUSED")
	}

	for {
		if runCtx.Err() != nil {
			break
		}
		if !cfg.WorkerPaused {
			if err := procesador.RunOnce(runCtx); err != nil {
				log.Printf("worker run once: %v", err)
			}
			if emailProcessor != nil {
				if err := emailProcessor.RunOnce(runCtx); err != nil {
					log.Printf("worker email run once: %v", err)
				}
			}
			if err := webhookProcessor.RunOnce(runCtx); err != nil {
				log.Printf("worker webhook run once: %v", err)
			}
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
