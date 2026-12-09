package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres/migrate"
	factapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/app"
	gestionapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/app"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/config"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("tenant: %v", err)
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
	if err := migrate.Up(ctx, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	ruc := getenv("TENANT_RUC", "")
	razon := getenv("TENANT_RAZON_SOCIAL", "")
	adminEmail := getenv("TENANT_ADMIN_EMAIL", "")
	adminPassword := getenv("TENANT_ADMIN_PASSWORD", "")
	if ruc == "" || razon == "" || adminEmail == "" || adminPassword == "" {
		return fmt.Errorf("TENANT_RUC, TENANT_RAZON_SOCIAL, TENANT_ADMIN_EMAIL y TENANT_ADMIN_PASSWORD son requeridos")
	}

	empresas := postgres.NewEmpresaRepository(pool)
	usuarios := postgres.NewUsuarioRepository(pool)
	series := postgres.NewSeriesGestionRepository(pool)
	clientes := postgres.NewClienteRepository(pool)
	productos := postgres.NewProductoRepository(pool)
	configCatalogo := postgres.NewConfigCatalogoRepository(pool)
	service := gestionapp.NewService(empresas, usuarios, series, clientes, productos, productos, configCatalogo)

	empresaID, err := ensureEmpresa(ctx, pool, service, ruc, razon)
	if err != nil {
		return err
	}
	if err := ensureUsuario(ctx, service, usuarios, empresaID, adminEmail, adminPassword, "Administrador", gestiondomain.RolAdministrador); err != nil {
		return err
	}
	if err := ensureSeries(ctx, service, empresaID); err != nil {
		return err
	}

	if cfg.SunatSOLUser != "" {
		if cfg.SunatCertPath == "" || cfg.SunatCertPassword == "" || cfg.SunatSOLPassword == "" {
			return fmt.Errorf("para configurar SUNAT se requieren SUNAT_CERT_PATH, SUNAT_CERT_PASSWORD y SUNAT_SOL_PASSWORD")
		}
		if cfg.SecretsMasterKey == "" {
			return fmt.Errorf("SECRETS_MASTER_KEY es requerida para guardar credenciales SUNAT")
		}
		pfx, err := os.ReadFile(cfg.SunatCertPath)
		if err != nil {
			return fmt.Errorf("leer certificado: %w", err)
		}
		cipher, err := secrets.NewCipher(cfg.SecretsMasterKey)
		if err != nil {
			return fmt.Errorf("secrets: %w", err)
		}
		credsRepo := postgres.NewSunatCredencialesRepository(pool, cipher)
		svc := &factapp.CredencialesSunat{Repo: credsRepo, AllowProduction: cfg.SunatAllowProduction}
		if err := svc.Guardar(ctx, empresaID, factapp.GuardarCredencialesInput{
			RUC:          ruc,
			SOLUser:      cfg.SunatSOLUser,
			SOLPassword:  &cfg.SunatSOLPassword,
			CertPFX:      pfx,
			CertPassword: &cfg.SunatCertPassword,
			Env:          cfg.SunatEnv,
			MinInterval:  cfg.SunatMinInterval,
			MaxEnviosDia: intEnv("SUNAT_MAX_ENVIOS_DIA", 200),
			Activo:       boolPtr(true),
		}); err != nil {
			return fmt.Errorf("guardar credenciales SUNAT: %w", err)
		}
	}

	apiKeys := postgres.NewAPIKeysRepository(pool)
	key, hash, err := platformauth.GenerateAPIKey()
	if err != nil {
		return err
	}
	info, err := apiKeys.Crear(ctx, platformauth.APIKeyInfo{
		ID:                uuid.NewString(),
		EmpresaID:         empresaID,
		Nombre:            getenv("TENANT_API_KEY_NAME", "tenant-cli"),
		KeyPrefix:         key[:8],
		Scopes:            scopesEnv("TENANT_API_KEY_SCOPES", platformauth.ScopesNegocio()),
		RateLimitPerMin:   intEnv("API_KEY_RATE_LIMIT_PER_MIN", 60),
		DailyRequestLimit: intEnv("TENANT_API_KEY_DAILY_LIMIT", 1000),
		Activo:            true,
	}, hash)
	if err != nil {
		return fmt.Errorf("crear api key: %w", err)
	}

	fmt.Printf("EmpresaID: %s\nRUC: %s\nAdmin: %s\nAPI key id: %s\nAPI key (se muestra una sola vez): %s\n",
		empresaID, ruc, adminEmail, info.ID, key)
	return nil
}

func ensureEmpresa(ctx context.Context, pool *pgxpool.Pool, service *gestionapp.Service, ruc, razonSocial string) (string, error) {
	var id string
	err := pool.QueryRow(ctx, `SELECT id FROM empresas WHERE ruc = $1`, ruc).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("buscar empresa: %w", err)
	}
	empresa, err := service.CrearEmpresa(ctx, gestionapp.CrearEmpresaInput{
		RUC: ruc, RazonSocial: razonSocial, DomicilioFiscal: "Lima, Perú", Regimen: "general",
	})
	if err == nil {
		return empresa.ID, nil
	}
	if !errors.Is(err, gestiondomain.ErrConflicto) {
		return "", fmt.Errorf("crear empresa: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM empresas WHERE ruc = $1`, ruc).Scan(&id); err != nil {
		return "", fmt.Errorf("empresa en conflicto pero no legible: %w", err)
	}
	return id, nil
}

func ensureUsuario(
	ctx context.Context,
	service *gestionapp.Service,
	usuarios gestionapp.UsuarioRepository,
	empresaID, email, password, nombre string,
	rol gestiondomain.Rol,
) error {
	_, err := usuarios.ObtenerPorEmail(ctx, gestiondomain.NormalizarEmail(email))
	if err == nil {
		return nil
	}
	if !errors.Is(err, gestiondomain.ErrNoEncontrado) {
		return fmt.Errorf("buscar usuario %s: %w", email, err)
	}
	if _, err := service.CrearUsuario(ctx, empresaID, gestionapp.CrearUsuarioInput{
		Email: email, Password: password, Nombre: nombre, Rol: rol,
	}); err != nil && !errors.Is(err, gestiondomain.ErrConflicto) {
		return fmt.Errorf("crear usuario %s: %w", email, err)
	}
	return nil
}

func ensureSeries(ctx context.Context, service *gestionapp.Service, empresaID string) error {
	for _, serie := range []gestionapp.CrearSerieInput{
		{Tipo: gestiondomain.TipoBoleta, Serie: "B001", Siguiente: 1},
		{Tipo: gestiondomain.TipoFactura, Serie: "F001", Siguiente: 1},
	} {
		if _, err := service.CrearSerie(ctx, empresaID, serie); err != nil && !errors.Is(err, gestiondomain.ErrConflicto) {
			return fmt.Errorf("crear serie %s: %w", serie.Serie, err)
		}
	}
	return nil
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func intEnv(key string, fallback int) int {
	value := getenv(key, "")
	if value == "" {
		return fallback
	}
	var parsed int
	if _, err := fmt.Sscanf(value, "%d", &parsed); err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

// scopesEnv lee una lista separada por comas. Si el valor es inválido se usa
// el fallback: una key con permisos incompletos es preferible a un arranque
// roto del CLI de provisión.
func scopesEnv(key string, fallback []string) []string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	scopes, err := platformauth.ValidarScopes(strings.Split(value, ","))
	if err != nil {
		return fallback
	}
	return scopes
}

func boolPtr(v bool) *bool { return &v }
