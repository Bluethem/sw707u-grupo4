package apitest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/firma"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/pdf"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres/migrate"
	redisadapter "github.com/Bluethem/sw707u-grupo4/src/backend/adapters/redis"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/storage"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat"
	factapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/app"
	gestionapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/app"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
	plataformaapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/app"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/httpapi"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/secrets"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/webhooks"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	redislib "github.com/redis/go-redis/v9"
)

type harnessEmpresaReader struct {
	repo *postgres.EmpresaRepository
}

func (r harnessEmpresaReader) Obtener(ctx context.Context, empresaID string) (string, string, error) {
	e, err := r.repo.Obtener(ctx, empresaID)
	if err != nil {
		return "", "", err
	}
	return e.RUC, e.RazonSocial, nil
}

type harness struct {
	server   *httptest.Server
	pool     *pgxpool.Pool
	redis    *redislib.Client
	storage  *storage.Fake
	gestion  *gestionapp.Service
	usuarios *postgres.UsuarioRepository
	sessions *redisadapter.SessionStore
	// documentos firma el resumen diario y la baja en el worker de prueba.
	documentos *factapp.Documentos
	// consultaRUC permite apuntar los proveedores RUC a servidores de prueba.
	consultaRUC *postgres.ConsultaRUC
	padronCarga *postgres.PadronCarga
}

type seedData struct {
	EmpresaID     string
	AdminID       string
	AdminEmail    string
	AdminPassword string
	Token         string
}

type platformSeed struct {
	Email    string
	Password string
	Token    string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	databaseURL := os.Getenv("DATABASE_URL")
	redisURL := os.Getenv("REDIS_URL")
	if databaseURL == "" || redisURL == "" {
		t.Skip("tests API requieren DATABASE_URL y REDIS_URL")
	}
	// Evita TRUNCATE accidental de la DB demo de Compose (`flowfacture`).
	if dbName := postgresDBName(databaseURL); dbName == "flowfacture" {
		t.Fatalf("DATABASE_URL apunta a %q (demo Compose). Usa flowfacture_test u otra DB descartable", dbName)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("conectar Postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping Postgres: %v", err)
	}
	if err := migrate.Up(ctx, pool); err != nil {
		t.Fatalf("migrar Postgres: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		TRUNCATE TABLE
			auditoria, outbox_envios, resumen_comprobantes, resumenes_diarios,
			comprobante_lineas, comprobantes, stock_movimientos,
			productos_stock, productos, series_correlativos, clientes, usuarios,
			config_catalogo, empresas, solicitudes_acceso, platform_admins,
			email_outbox, invitaciones, webhook_entregas, auditoria_plataforma, perfiles_usuario,
			cronograma_vencimientos, periodos_tributarios, password_verificaciones
		RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("limpiar Postgres: %v", err)
	}
	// Catálogos SUNAT y parámetros vuelven a su estado inicial.
	if _, err := pool.Exec(ctx, `
		DELETE FROM catalogo_sunat WHERE NOT oficial;
		UPDATE catalogo_sunat SET
		  habilitado = (catalogo = '03' AND codigo IN ('NIU','ZZ','KGM','LTR','MTR','BX'))
		            OR (catalogo = '07' AND codigo IN ('10','20','30'))
		            OR (catalogo = '09' AND codigo IN ('01','06','07'));
		UPDATE parametros_plataforma SET valor = CASE clave
		  WHEN 'empresas.max_cajeros_default' THEN '5'
		  WHEN 'catalogo.precio_minimo_default' THEN '0.01'
		  WHEN 'catalogo.carga_max_filas_default' THEN '500'
		  WHEN 'catalogo.carga_max_filas_tope' THEN '2000'
		  WHEN 'catalogo.carga_max_mb_default' THEN '2'
		  WHEN 'catalogo.carga_max_mb_tope' THEN '20'
		  WHEN 'consulta_ruc.timeout_segundos' THEN '10'
		  ELSE valor END`); err != nil {
		t.Fatalf("restablecer catálogos: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE ruc_proveedores SET activo = false, token_enc = NULL, token_final = '',
		  consultas = 0, errores = 0, ultimo_uso = NULL, ultimo_error = '', ultimo_error_en = NULL,
		  cupo_mensual = NULL, limite_diario = NULL, cupo_reportado_total = NULL,
		  cupo_reportado_restante = NULL, cupo_reportado_en = NULL, cupo_reportado_fuente = '', cupo_reportado_base = 0;
		DELETE FROM ruc_proveedor_uso`); err != nil {
		t.Fatalf("limpiar proveedores RUC: %v", err)
	}

	redisOptions, err := redislib.ParseURL(redisURL)
	if err != nil {
		t.Fatalf("parsear REDIS_URL: %v", err)
	}
	if redisOptions.DB == 0 {
		t.Fatalf("REDIS_URL debe apuntar a una DB de test distinta de 0 (por ejemplo /1)")
	}
	redisClient := redislib.NewClient(redisOptions)
	t.Cleanup(func() { _ = redisClient.Close() })
	if err := redisClient.Ping(ctx).Err(); err != nil {
		t.Fatalf("ping Redis: %v", err)
	}
	if err := redisClient.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("limpiar Redis: %v", err)
	}

	empresas := postgres.NewEmpresaRepository(pool)
	usuarios := postgres.NewUsuarioRepository(pool)
	series := postgres.NewSeriesGestionRepository(pool)
	clientes := postgres.NewClienteRepository(pool)
	productos := postgres.NewProductoRepository(pool)
	configCatalogo := postgres.NewConfigCatalogoRepository(pool)
	gestion := gestionapp.NewService(empresas, usuarios, series, clientes, productos, productos, configCatalogo).
		ConAuditoria(postgres.NewAuditoriaRepository(pool))
	sessions := redisadapter.NewSessionStore(redisClient, time.Hour)
	uow := postgres.NewUnitOfWork(pool)
	comprobantes := postgres.NewComprobante()
	query := postgres.NewComprobanteQuery(pool)
	blobStore := storage.NewFake()
	empresaDoc := func(ctx context.Context, empresaID string) (string, string, error) {
		e, err := empresas.Obtener(ctx, empresaID)
		if err != nil {
			return "", "", err
		}
		return e.RUC, e.RazonSocial, nil
	}
	emisor := &factapp.Emisor{
		UoW: uow, Stock: postgres.NewStock(),
		Productos: postgres.NewProductoEmisionConsulta(pool),
		Series:    postgres.NewSeries(), Comps: comprobantes, Outbox: postgres.NewOutbox(),
		Firma: firma.Fake{}, PDF: pdf.Fake{}, Storage: blobStore,
		Empresas: harnessEmpresaReader{repo: empresas},
		Notas:    comprobantes,
		Regimen:  postgres.NewTributarioRepository(pool),
	}
	documentosSvc := &factapp.Documentos{
		Query: query, Storage: blobStore, Firma: firma.Fake{}, Pdf: pdf.Fake{},
		Empresa: empresaDoc,
	}
	consultaStore := redisadapter.NewConsultaStore(redisClient)
	consultaSvc := &factapp.Consulta{Repo: query, Tokens: consultaStore}
	comprobanteSvc := &factapp.Comprobantes{
		UoW: uow, Query: query, Lifecycle: comprobantes,
		Outbox: postgres.NewOutbox(), OutboxRead: query, Notas: query,
	}
	resumenRepo := postgres.NewResumenRepository(pool)
	resumenSvc := &factapp.Resumenes{
		UoW: uow, Store: resumenRepo, Outbox: postgres.NewOutbox(),
	}
	reporteRepo := postgres.NewReporteRepository(pool)
	reporteSvc := &factapp.Reportes{Store: reporteRepo}
	apiKeysRepo := postgres.NewAPIKeysRepository(pool)
	solicitudesSvc := plataformaapp.NewService(postgres.NewSolicitudRepository(pool))
	testCipher, err := secrets.NewCipher("ZGV2bG9jYWwtMDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY=")
	if err != nil {
		t.Fatalf("cifrador de prueba: %v", err)
	}
	padronRUC := postgres.NewPadronRUC(pool)
	consultaRUC := postgres.NewConsultaRUC(pool, testCipher, padronRUC)
	padronCarga := postgres.NewPadronCarga(pool)
	padronCarga.AlTerminar = padronRUC.Olvidar
	consultaRUC.BaseURLs = map[string]string{}
	solicitudesSvc.RUC = consultaRUC
	solicitudesUsuarioRepo := postgres.NewSolicitudUsuarioRepository(pool)
	platformAdminsRepo := postgres.NewPlatformAdminRepository(pool)
	plataformaRepo := postgres.NewPlataformaRepository(pool)
	auditoriaPlataformaRepo := postgres.NewAuditoriaPlataformaRepository(pool)
	webhookSvc := webhooks.NewService(postgres.NewWebhookRepository(pool), postgres.NewComprobanteQuery(pool))
	notificacionesSvc := notificaciones.NewService(
		postgres.NewEmailOutboxRepository(pool),
		postgres.NewInvitacionRepository(pool),
		"http://localhost:3000",
	)
	server := httptest.NewServer(httpapi.NewAPIHandler(httpapi.Dependencies{
		Gestion: gestion, Usuarios: usuarios, Sessions: sessions,
		Emisor: emisor, Query: query, Comprobantes: comprobanteSvc, Documentos: documentosSvc,
		Consulta: consultaSvc, Resumenes: resumenSvc, Reportes: reporteSvc,
		DatosPersonales:        postgres.NewDatosPersonalesRepository(pool),
		ConsultaRUC:            consultaRUC,
		Catalogos:              postgres.NewCatalogosPlataforma(pool),
		Perfiles:               postgres.NewPerfilesRepository(pool),
		PadronCarga:            padronCarga,
		Tributario:             postgres.NewTributarioRepository(pool),
		Tareas:                 postgres.NewTareasRepository(pool),
		PasswordVerificaciones: postgres.NewPasswordVerificacionRepository(pool),
		APIKeys:                apiKeysRepo,
		Solicitudes:            solicitudesSvc,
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
		// Holgado: los tests de rate limit crean su propia key con límite 1.
		RateLimitPerMin: 600,
	}))
	t.Cleanup(server.Close)

	return &harness{
		server: server, pool: pool, redis: redisClient, storage: blobStore, gestion: gestion,
		usuarios: usuarios, sessions: sessions, documentos: documentosSvc, consultaRUC: consultaRUC, padronCarga: padronCarga,
	}
}

func (h *harness) newProcesadorEnvio(mode sunat.Mode) *factapp.ProcesadorEnvio {
	return &factapp.ProcesadorEnvio{
		Outbox:       postgres.NewOutboxConsumer(h.pool),
		Comprobantes: postgres.NewComprobanteQuery(h.pool),
		Resumenes:    postgres.NewResumenRepository(h.pool),
		Bajas:        postgres.NewBajaRepository(h.pool),
		Documentos:   h.documentos,
		Storage:      h.storage,
		Sunat:        sunat.NewFake(mode),
		EsperaTicket: time.Nanosecond,
		Webhooks:     webhooks.NewService(postgres.NewWebhookRepository(h.pool), postgres.NewComprobanteQuery(h.pool)),
		Stock:        postgres.NewStockReposicion(h.pool),
		BatchSize:    10,
		MaxIntentos:  5,
		BackoffBase:  time.Second,
	}
}

func (h *harness) SeedEmpresaAdmin(t *testing.T) seedData {
	t.Helper()
	const (
		email    = "admin@empresa.test"
		password = "Admin123!"
	)
	empresa, err := h.gestion.CrearEmpresa(context.Background(), gestionapp.CrearEmpresaInput{
		RUC: "20100070970", RazonSocial: "Empresa API SAC",
		DomicilioFiscal: "Lima", Regimen: "general",
	})
	if err != nil {
		t.Fatalf("seed empresa: %v", err)
	}
	admin, err := h.gestion.CrearUsuario(context.Background(), empresa.ID, gestionapp.CrearUsuarioInput{
		Email: email, Password: password, Nombre: "Admin API", Rol: gestiondomain.RolAdministrador,
	})
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	token, err := redisadapter.GenerateToken()
	if err != nil {
		t.Fatalf("generar token seed: %v", err)
	}
	if err := h.sessions.Create(context.Background(), token, redisadapter.SessionData{
		UserID: admin.ID, EmpresaID: empresa.ID, Rol: string(admin.Rol),
	}); err != nil {
		t.Fatalf("crear sesion seed: %v", err)
	}
	return seedData{
		EmpresaID: empresa.ID, AdminID: admin.ID, AdminEmail: email,
		AdminPassword: password, Token: token,
	}
}

// SeedOtraEmpresaAdmin crea una segunda empresa con su administrador y devuelve
// un token de sesión real, para probar el aislamiento entre empresas. La sesión
// debe ser de un usuario existente: lookupSession valida al usuario en la base.
func (h *harness) SeedOtraEmpresaAdmin(t *testing.T) string {
	t.Helper()
	empresa, err := h.gestion.CrearEmpresa(context.Background(), gestionapp.CrearEmpresaInput{
		RUC: "20100070988", RazonSocial: "Empresa B SAC", DomicilioFiscal: "Cusco", Regimen: "general",
	})
	if err != nil {
		t.Fatalf("seed empresa B: %v", err)
	}
	admin, err := h.gestion.CrearUsuario(context.Background(), empresa.ID, gestionapp.CrearUsuarioInput{
		Email: "admin@empresa-b.test", Password: "AdminB123!", Nombre: "Admin B", Rol: gestiondomain.RolAdministrador,
	})
	if err != nil {
		t.Fatalf("seed admin B: %v", err)
	}
	token, err := redisadapter.GenerateToken()
	if err != nil {
		t.Fatalf("generar token B: %v", err)
	}
	if err := h.sessions.Create(context.Background(), token, redisadapter.SessionData{
		UserID: admin.ID, EmpresaID: empresa.ID, Rol: string(admin.Rol),
	}); err != nil {
		t.Fatalf("crear sesion B: %v", err)
	}
	return token
}

// SeedAPIKey crea una API key real en la base y devuelve el valor en claro.
func (h *harness) SeedAPIKey(
	t *testing.T, empresaID string, scopes []string, rateLimitPerMin, dailyRequestLimit int,
) string {
	t.Helper()
	key, hash, err := platformauth.GenerateAPIKey()
	if err != nil {
		t.Fatalf("generar api key: %v", err)
	}
	if _, err := postgres.NewAPIKeysRepository(h.pool).Crear(context.Background(), platformauth.APIKeyInfo{
		ID:                uuid.NewString(),
		EmpresaID:         empresaID,
		Nombre:            "api-key-test",
		KeyPrefix:         key[:8],
		Scopes:            scopes,
		RateLimitPerMin:   rateLimitPerMin,
		DailyRequestLimit: dailyRequestLimit,
		Activo:            true,
	}, hash); err != nil {
		t.Fatalf("crear api key: %v", err)
	}
	return key
}

// SeedUsuarioRol crea un usuario de tenant con el rol pedido y devuelve un
// token de sesión real. Los superadmins ya no son usuarios de tenant.
func (h *harness) SeedUsuarioRol(t *testing.T, empresaID string, rol gestiondomain.Rol) string {
	t.Helper()
	usuario, err := h.gestion.CrearUsuario(context.Background(), empresaID, gestionapp.CrearUsuarioInput{
		Email: "rol-" + uuid.NewString() + "@empresa.test", Password: "Clave12345!",
		Nombre: "Usuario " + string(rol), Rol: rol,
	})
	if err != nil {
		t.Fatalf("seed usuario %s: %v", rol, err)
	}
	token, err := redisadapter.GenerateToken()
	if err != nil {
		t.Fatalf("generar token %s: %v", rol, err)
	}
	if err := h.sessions.Create(context.Background(), token, redisadapter.SessionData{
		UserID: usuario.ID, EmpresaID: empresaID, Rol: string(usuario.Rol),
	}); err != nil {
		t.Fatalf("crear sesion %s: %v", rol, err)
	}
	return token
}

// SeedPlatformAdmin crea una identidad de plataforma y una sesión con scope
// platform, sin empresa asociada.
func (h *harness) SeedPlatformAdmin(t *testing.T) platformSeed {
	t.Helper()
	email := "platform-" + uuid.NewString() + "@flowfacture.local"
	password := "Super123!"
	hash, err := platformauth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash superadmin: %v", err)
	}
	admin, err := postgres.NewPlatformAdminRepository(h.pool).Crear(
		context.Background(), plataformadomain.Admin{
			ID: uuid.NewString(), Email: email, PasswordHash: hash,
			Nombre: "Superadmin E2E", Activo: true,
		},
	)
	if err != nil {
		t.Fatalf("crear superadmin: %v", err)
	}
	token, err := redisadapter.GenerateToken()
	if err != nil {
		t.Fatalf("generar token superadmin: %v", err)
	}
	if err := h.sessions.Create(context.Background(), token, redisadapter.SessionData{
		UserID: admin.ID, Rol: platformauth.RolSuperadmin, Scope: "platform",
	}); err != nil {
		t.Fatalf("crear sesion superadmin: %v", err)
	}
	return platformSeed{Email: email, Password: password, Token: token}
}

func (h *harness) SeedEmisionReady(t *testing.T) seedData {
	t.Helper()
	seed := h.SeedEmpresaAdmin(t)
	ctx := context.Background()
	if _, err := h.pool.Exec(ctx, `
		INSERT INTO productos (
			id, empresa_id, codigo, descripcion, unidad, precio, afectacion, controla_stock, activo
		) VALUES ('p1', $1, 'P1', 'Producto emision test', 'NIU', 118.00, 'gravado', true, true)`,
		seed.EmpresaID,
	); err != nil {
		t.Fatalf("seed producto de emision: %v", err)
	}
	if _, err := h.pool.Exec(ctx, `
		INSERT INTO productos_stock (empresa_id, producto_id, cantidad)
		VALUES ($1, 'p1', 10)`,
		seed.EmpresaID,
	); err != nil {
		t.Fatalf("seed stock de emision: %v", err)
	}
	if _, err := h.pool.Exec(ctx, `
		INSERT INTO series_correlativos (empresa_id, tipo, serie, siguiente, activa)
		VALUES ($1, 'boleta', 'B001', 1, true)`,
		seed.EmpresaID,
	); err != nil {
		t.Fatalf("seed serie de emision: %v", err)
	}
	return seed
}

func (h *harness) request(t *testing.T, method, path, token string, body any) *http.Response {
	t.Helper()
	return h.requestWithHeaders(t, method, path, token, body, nil)
}

func (h *harness) requestWithHeaders(
	t *testing.T,
	method, path, token string,
	body any,
	headers map[string]string,
) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("codificar request: %v", err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, h.server.URL+path, reader)
	if err != nil {
		t.Fatalf("crear request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	res, err := h.server.Client().Do(req)
	if err != nil {
		t.Fatalf("ejecutar request: %v", err)
	}
	return res
}

func decodeResponse(t *testing.T, res *http.Response, target any) {
	t.Helper()
	defer res.Body.Close()
	if err := json.NewDecoder(res.Body).Decode(target); err != nil {
		t.Fatalf("decodificar respuesta HTTP %d: %v", res.StatusCode, err)
	}
}

func requireStatus(t *testing.T, res *http.Response, want int) {
	t.Helper()
	if res.StatusCode == want {
		return
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	t.Fatalf("status = %d, esperado %d; body=%s", res.StatusCode, want, body)
}

func postgresDBName(databaseURL string) string {
	u, err := url.Parse(databaseURL)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Path, "/")
}
