package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres/migrate"
	gestionapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/app"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultRUC            = "20100070970"
	defaultRazonSocial    = "FlowFacture Demo SAC"
	defaultAdminEmail     = "admin@flowfacture.local"
	defaultAdminPassword  = "Admin123!"
	defaultCajeroEmail    = "cajero@flowfacture.local"
	defaultCajeroPassword = "Cajero123!"
	// Superadmin de demo (dueño de la plataforma): solo para desarrollo local.
	defaultSuperEmail    = "superadmin@flowfacture.local"
	defaultSuperPassword = "Super123!"
	defaultProductoCodigo = "SKU-1"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("seed: %v", err)
	}
}

func run() error {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return fmt.Errorf("DATABASE_URL es requerida")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("conectar a Postgres: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping a Postgres: %w", err)
	}
	if err := migrate.Up(ctx, pool); err != nil {
		return fmt.Errorf("ejecutar migraciones: %w", err)
	}

	empresas := postgres.NewEmpresaRepository(pool)
	usuarios := postgres.NewUsuarioRepository(pool)
	series := postgres.NewSeriesGestionRepository(pool)
	clientes := postgres.NewClienteRepository(pool)
	productos := postgres.NewProductoRepository(pool)
	configCatalogo := postgres.NewConfigCatalogoRepository(pool)
	service := gestionapp.NewService(empresas, usuarios, series, clientes, productos, productos, configCatalogo)

	ruc := getenv("SEED_RUC", defaultRUC)
	razonSocial := getenv("SEED_RAZON_SOCIAL", defaultRazonSocial)
	adminEmail := getenv("SEED_ADMIN_EMAIL", defaultAdminEmail)
	adminPassword := getenv("SEED_ADMIN_PASSWORD", defaultAdminPassword)
	cajeroEmail := getenv("SEED_CAJERO_EMAIL", defaultCajeroEmail)
	cajeroPassword := getenv("SEED_CAJERO_PASSWORD", defaultCajeroPassword)

	superEmail := gestiondomain.NormalizarEmail(getenv("SEED_SUPERADMIN_EMAIL", defaultSuperEmail))
	superPassword := getenv("SEED_SUPERADMIN_PASSWORD", defaultSuperPassword)
	superCreado, err := ensureSuperadmin(ctx, pool, superEmail, superPassword)
	if err != nil {
		return err
	}

	empresaID, createdFresh, err := ensureEmpresa(ctx, pool, service, ruc, razonSocial)
	if err != nil {
		return err
	}

	if err := ensureUsuario(ctx, service, usuarios, empresaID, adminEmail, adminPassword, "Administrador", gestiondomain.RolAdministrador); err != nil {
		return err
	}
	if err := ensureUsuario(ctx, service, usuarios, empresaID, cajeroEmail, cajeroPassword, "Cajero demo", gestiondomain.RolCajero); err != nil {
		return err
	}
	if err := ensureSeries(ctx, service, empresaID); err != nil {
		return err
	}
	if err := ensureSeriesNotaCredito(ctx, pool, empresaID); err != nil {
		return err
	}
	if err := ensureConfigCatalogo(ctx, pool, empresaID); err != nil {
		return err
	}
	if err := ensureDemoCatalog(ctx, service, empresaID); err != nil {
		return err
	}
	if err := ensureDemoClientes(ctx, service, empresaID); err != nil {
		return err
	}

	ventas, err := ensureDemoVentas(ctx, pool, empresaID)
	if err != nil {
		return err
	}

	fmt.Printf("Seed completado\nEmpresa: %s (%s)\nAdmin: %s / %s\nCajero: %s / %s\nSeries: B001, F001\nProductos: %d (incluye %s)\nClientes: %d\n",
		razonSocial, ruc, adminEmail, adminPassword, cajeroEmail, cajeroPassword,
		len(demoProductos), defaultProductoCodigo, len(demoClientes))
	if superCreado {
		fmt.Printf("Superadmin: %s / %s (creado)\n", superEmail, superPassword)
	} else {
		fmt.Printf("Superadmin: %s (ya existía; su contraseña no se cambió)\n", superEmail)
	}
	if createdFresh {
		fmt.Println("Empresa creada en esta ejecución.")
	} else {
		fmt.Printf("EmpresaID existente: %s\n", empresaID)
	}
	if ventas.Aplicado {
		fmt.Printf("Comprobantes demo: %d boletas + %d facturas (hoy: %d vigentes / %d anulados)\n",
			ventas.Boletas, ventas.Facturas, ventas.HoyVigentes, ventas.HoyAnulados)
		fmt.Printf("Resúmenes diarios: %d aceptados (días -%v). Hoy y ayer quedan libres para Generar.\n",
			len(ventas.ResumenDias), ventas.ResumenDias)
		fmt.Println("En /admin/reportes usa el rango de los últimos 30 días para ver el histórico.")
	} else {
		fmt.Println("Ventas demo ya aplicadas (no se duplicaron comprobantes).")
	}
	// RUC ficticios de prueba para el alta (proveedor "demo", sin token). Solo
	// se activa si no hay ninguna API real activa: si ya configuraste
	// ApiPeruDev, Factiliza o Zodipe, el seed no vuelve a encender el demo.
	tag, err := pool.Exec(ctx, `
		UPDATE ruc_proveedores SET activo = true
		WHERE id = 'demo'
		  AND NOT EXISTS (SELECT 1 FROM ruc_proveedores WHERE id <> 'demo' AND activo)`)
	if err != nil {
		return fmt.Errorf("activar proveedor RUC demo: %w", err)
	}
	if tag.RowsAffected() > 0 {
		fmt.Println("Consulta RUC: proveedor demo activo (RUC de prueba 20999900012, 10999900025, …; ver /plataforma/consulta-ruc).")
	} else {
		fmt.Println("Consulta RUC: hay APIs reales activas; el proveedor demo no se tocó.")
	}
	return nil
}

func ensureEmpresa(ctx context.Context, pool *pgxpool.Pool, service *gestionapp.Service, ruc, razonSocial string) (string, bool, error) {
	var id string
	err := pool.QueryRow(ctx, `SELECT id FROM empresas WHERE ruc = $1`, ruc).Scan(&id)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, fmt.Errorf("buscar empresa: %w", err)
	}

	empresa, err := service.CrearEmpresa(ctx, gestionapp.CrearEmpresaInput{
		RUC: ruc, RazonSocial: razonSocial, DomicilioFiscal: "Av. Javier Prado 1234, Lima", Regimen: "general",
	})
	if err == nil {
		return empresa.ID, true, nil
	}
	if !errors.Is(err, gestiondomain.ErrConflicto) {
		return "", false, fmt.Errorf("crear empresa: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM empresas WHERE ruc = $1`, ruc).Scan(&id); err != nil {
		return "", false, fmt.Errorf("empresa en conflicto pero no legible: %w", err)
	}
	return id, false, nil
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

// ensureSeriesNotaCredito crea FC01 y BC01 (notas de crédito de facturas y
// boletas); la gestión de series del panel solo maneja facturas y boletas.
func ensureSeriesNotaCredito(ctx context.Context, pool *pgxpool.Pool, empresaID string) error {
	for _, serie := range []string{"FC01", "BC01"} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO series_correlativos (empresa_id, tipo, serie, siguiente, activa)
			VALUES ($1, 'nota_credito', $2, 1, true) ON CONFLICT DO NOTHING`, empresaID, serie); err != nil {
			return fmt.Errorf("crear serie %s: %w", serie, err)
		}
	}
	return nil
}

func ensureConfigCatalogo(ctx context.Context, pool *pgxpool.Pool, empresaID string) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO config_catalogo (empresa_id)
		VALUES ($1)
		ON CONFLICT (empresa_id) DO NOTHING`,
		empresaID,
	)
	if err != nil {
		return fmt.Errorf("seed config_catalogo: %w", err)
	}
	return nil
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// ensureSuperadmin crea el superadmin de demo si no existe. Si ya existe no
// toca su contraseña (puede haberla cambiado desde Mi perfil).
func ensureSuperadmin(ctx context.Context, pool *pgxpool.Pool, email, password string) (bool, error) {
	if err := gestiondomain.ValidarEmail(email); err != nil {
		return false, fmt.Errorf("SEED_SUPERADMIN_EMAIL: %w", err)
	}
	repo := postgres.NewPlatformAdminRepository(pool)
	existente, err := repo.ObtenerPorEmail(ctx, email)
	if err != nil {
		return false, fmt.Errorf("buscar superadmin: %w", err)
	}
	if existente != nil {
		return false, nil
	}
	hash, err := platformauth.HashPassword(password)
	if err != nil {
		return false, err
	}
	if _, err := repo.Crear(ctx, plataformadomain.Admin{
		ID: uuid.NewString(), Email: email, PasswordHash: hash, Nombre: "Superadmin demo", Activo: true,
	}); err != nil {
		return false, fmt.Errorf("crear superadmin: %w", err)
	}
	return true, nil
}
