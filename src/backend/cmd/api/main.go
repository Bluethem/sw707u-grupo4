package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/firma"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/pdf"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres/migrate"
	redisadapter "github.com/Bluethem/sw707u-grupo4/src/backend/adapters/redis"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/storage"
	factapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/app"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	gestionapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/app"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
	plataformaapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/app"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/config"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/httpapi"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/secrets"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/webhooks"
	"github.com/jackc/pgx/v5/pgxpool"
	redislib "github.com/redis/go-redis/v9"
)

type emisorEmpresaReader struct {
	repo *postgres.EmpresaRepository
}

func (r emisorEmpresaReader) Obtener(ctx context.Context, empresaID string) (string, string, error) {
	e, err := r.repo.Obtener(ctx, empresaID)
	if err != nil {
		return "", "", err
	}
	return e.RUC, e.RazonSocial, nil
}

func main() {
	if err := run(); err != nil {
		log.Printf("api: %v", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := cfg.ValidateAPI(); err != nil {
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

	redisOptions, err := redislib.ParseURL(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("redis url: %w", err)
	}
	redisClient := redislib.NewClient(redisOptions)
	defer redisClient.Close()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis ping: %w", err)
	}

	empresas := postgres.NewEmpresaRepository(pool)
	usuarios := postgres.NewUsuarioRepository(pool)
	series := postgres.NewSeriesGestionRepository(pool)
	clientes := postgres.NewClienteRepository(pool)
	productos := postgres.NewProductoRepository(pool)
	configCatalogo := postgres.NewConfigCatalogoRepository(pool)
	gestion := gestionapp.NewService(empresas, usuarios, series, clientes, productos, productos, configCatalogo).
		ConAuditoria(postgres.NewAuditoriaRepository(pool))
	sessions := redisadapter.NewSessionStore(redisClient, cfg.SessionTTL)

	firmaPort, firmaMode, err := firma.NewFromPaths(cfg.SunatCertPath, cfg.SunatCertPassword)
	if err != nil {
		return fmt.Errorf("firma: %w", err)
	}
	log.Printf("firma=%s", firmaMode)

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
	var firmaFallback ports.FirmaPort
	if firmaMode == "fake" && cfg.SunatAllowFake {
		firmaFallback = firmaPort
	}
	firmaResolver := &firma.TenantResolver{Repo: credsRepo, Fallback: firmaFallback}
	credencialesSvc := &factapp.CredencialesSunat{Repo: credsRepo, AllowProduction: cfg.SunatAllowProduction}
	apiKeysRepo := postgres.NewAPIKeysRepository(pool)
	solicitudesSvc := plataformaapp.NewService(postgres.NewSolicitudRepository(pool))
	// El RUC de cada solicitud se contrasta con el padrón SUNAT importado.
	padronRUC := postgres.NewPadronRUC(pool)
	consultaRUC := postgres.NewConsultaRUC(pool, cipher, padronRUC)
	padronCarga := postgres.NewPadronCarga(pool)
	padronCarga.AlTerminar = padronRUC.Olvidar
	solicitudesSvc.RUC = consultaRUC
	solicitudesUsuarioRepo := postgres.NewSolicitudUsuarioRepository(pool)
	platformAdminsRepo := postgres.NewPlatformAdminRepository(pool)
	plataformaRepo := postgres.NewPlataformaRepository(pool)
	auditoriaPlataformaRepo := postgres.NewAuditoriaPlataformaRepository(pool)
	webhookSvc := webhooks.NewService(postgres.NewWebhookRepository(pool), postgres.NewComprobanteQuery(pool))

	var notificacionesSvc *notificaciones.Service
	if cfg.EmailEnabled {
		notificacionesSvc = notificaciones.NewService(
			postgres.NewEmailOutboxRepository(pool),
			postgres.NewInvitacionRepository(pool),
			cfg.FrontendPublicURL,
		)
	}

	uow := postgres.NewUnitOfWork(pool)
	comprobantes := postgres.NewComprobante()
	var blobs ports.StoragePort
	if cfg.BlobBackend == "postgres" || cfg.BlobBackend == "db" {
		blobs = storage.NewPostgres(pool)
	} else {
		blobs = storage.NewFS(cfg.BlobDir)
	}

	tributarioRepo := postgres.NewTributarioRepository(pool)
	emisor := &factapp.Emisor{
		UoW:       uow,
		Stock:     postgres.NewStock(),
		Productos: postgres.NewProductoEmisionConsulta(pool),
		Series:    postgres.NewSeries(),
		Comps:     comprobantes,
		Outbox:    postgres.NewOutbox(),
		Firma:     firmaPort,
		FirmaFor:  firmaResolver,
		PDF:       pdf.New(cfg.FrontendPublicURL),
		Storage:   blobs,
		Empresas:  emisorEmpresaReader{repo: empresas},
		Notas:     comprobantes,
		Regimen:   tributarioRepo,
	}
	query := postgres.NewComprobanteQuery(pool)
	comprobanteSvc := &factapp.Comprobantes{
		UoW: uow, Query: query, Lifecycle: comprobantes,
		Outbox: postgres.NewOutbox(), OutboxRead: query, Notas: query,
	}
	resumenRepo := postgres.NewResumenRepository(pool)
	resumenSvc := &factapp.Resumenes{
		UoW: uow, Store: resumenRepo, Outbox: postgres.NewOutbox(),
	}
	empresaReader := emisorEmpresaReader{repo: empresas}
	documentosSvc := &factapp.Documentos{
		Query: query, Storage: emisor.Storage, Firma: emisor.Firma, FirmaFor: firmaResolver, Pdf: emisor.PDF,
		Empresa: func(ctx context.Context, empresaID string) (string, string, error) {
			return empresaReader.Obtener(ctx, empresaID)
		},
	}
	consultaStore := redisadapter.NewConsultaStore(redisClient)
	consultaSvc := &factapp.Consulta{Repo: query, Tokens: consultaStore}
	reporteSvc := &factapp.Reportes{Store: postgres.NewReporteRepository(pool)}
	handler := httpapi.NewAPIHandler(httpapi.Dependencies{
		Gestion: gestion, Usuarios: usuarios, Sessions: sessions,
		Emisor: emisor, Query: query, Comprobantes: comprobanteSvc, Documentos: documentosSvc,
		Consulta: consultaSvc, Resumenes: resumenSvc, Reportes: reporteSvc, CORSOrigins: cfg.CORSOrigins,
		DatosPersonales:        postgres.NewDatosPersonalesRepository(pool),
		Credenciales:           credencialesSvc,
		APIKeys:                apiKeysRepo,
		Solicitudes:            solicitudesSvc,
		FrontendURL:            cfg.FrontendPublicURL,
		ConsultaRUC:            consultaRUC,
		Catalogos:              postgres.NewCatalogosPlataforma(pool),
		Perfiles:               postgres.NewPerfilesRepository(pool),
		PadronCarga:            padronCarga,
		Tributario:             postgres.NewTributarioRepository(pool),
		Tareas:                 postgres.NewTareasRepository(pool),
		PasswordVerificaciones: postgres.NewPasswordVerificacionRepository(pool),
		SolicitudesUsuario:     solicitudesUsuarioRepo,
		Empresas:               empresas,
		PlatformAdmins:         platformAdminsRepo,
		Plataforma:             plataformaRepo,
		AuditoriaPlataforma:    auditoriaPlataformaRepo,
		Webhooks:               webhookSvc,
		Notificaciones:         notificacionesSvc,
		Uso:                    redisadapter.NewUsoStore(redisClient),
		Metrics:                postgres.NewMetricsRepository(pool),
		RateLimiter:            redisadapter.NewRedisLimiter(redisClient),
		RateLimitPerMin:        cfg.RateLimitPerMin, PublicRateLimitPerMin: cfg.PublicRateLimitPerMin,
		LoginRateLimitPerMin: cfg.LoginRateLimitPerMin,
	})

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	shutdownCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownDone := make(chan error, 1)
	go func() {
		<-shutdownCtx.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		shutdownDone <- server.Shutdown(ctx)
	}()

	log.Printf("api listening on %s", cfg.HTTPAddr)
	serveErr := server.ListenAndServe()
	stop()
	shutdownErr := <-shutdownDone
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return fmt.Errorf("listen: %w", serveErr)
	}
	if shutdownErr != nil {
		return fmt.Errorf("shutdown: %w", shutdownErr)
	}
	return nil
}
