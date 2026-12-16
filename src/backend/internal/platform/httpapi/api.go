package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	"io"
	"net/http"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/redis"
	factapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/app"
	facturaciondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	gestionapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/app"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
	plataformaapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/app"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/webhooks"
	"golang.org/x/crypto/bcrypt"
)

type PlatformAdminStore interface {
	ObtenerPorEmail(ctx context.Context, email string) (*plataformadomain.Admin, error)
	ObtenerPorID(ctx context.Context, id string) (*plataformadomain.Admin, error)
	ListarActivos(ctx context.Context) ([]plataformadomain.Admin, error)
	Actualizar(ctx context.Context, admin plataformadomain.Admin) error
}

type SessionStore interface {
	Create(context.Context, string, redis.SessionData) error
	Get(context.Context, string) (*redis.SessionData, error)
	Delete(context.Context, string) error
	DeleteForUser(ctx context.Context, userID, except string) (int, error)
}

type Dependencies struct {
	Gestion      *gestionapp.Service
	Usuarios     gestionapp.UsuarioRepository
	Sessions     SessionStore
	Emisor       *factapp.Emisor
	Query        ports.ComprobanteQuery
	Comprobantes *factapp.Comprobantes
	Documentos   *factapp.Documentos
	Consulta     *factapp.Consulta
	Resumenes    *factapp.Resumenes
	Reportes     *factapp.Reportes
	// ConsultaRUC administra los proveedores de consulta RUC (superadmin).
	ConsultaRUC ConsultaRUCAdmin
	// Catalogos: catálogos SUNAT, parámetros de plataforma y límite de cajeros.
	Catalogos *postgres.CatalogosPlataforma
	// Perfiles: foto y preferencias de cada persona.
	Perfiles *postgres.PerfilesRepository
	// PadronCarga: actualización del padrón de SUNAT desde la web.
	PadronCarga *postgres.PadronCarga
	// Tributario: regímenes, cronograma y periodos tributarios.
	Tributario *postgres.TributarioRepository
	// Tareas: pendientes de mantenimiento del inicio.
	Tareas *postgres.TareasRepository
	// PasswordVerificaciones guarda los códigos y enlaces de contraseña.
	PasswordVerificaciones *postgres.PasswordVerificacionRepository
	// DatosPersonales atiende los derechos ARCO de los clientes (Ley 29733).
	DatosPersonales DatosPersonalesStore
	Credenciales    *factapp.CredencialesSunat
	APIKeys         APIKeysStore
	CORSOrigins     []string

	Solicitudes *plataformaapp.Service

	SolicitudesUsuario SolicitudUsuarioStore
	Empresas           EmpresaFinder

	PlatformAdmins      PlatformAdminStore
	Plataforma          PlataformaStore
	Webhooks            *webhooks.Service
	AuditoriaPlataforma AuditoriaPlataformaStore

	Notificaciones *notificaciones.Service
	// FrontendURL arma enlaces que se registran en el log cuando no hay correo.
	FrontendURL string

	Uso     platformauth.UsoStore
	Metrics MetricsStore

	RateLimiter           RateLimiter
	RateLimitPerMin       int
	PublicRateLimitPerMin int
	LoginRateLimitPerMin  int
}

type API struct {
	gestion             *gestionapp.Service
	usuarios            gestionapp.UsuarioRepository
	sessions            SessionStore
	emisor              *factapp.Emisor
	query               ports.ComprobanteQuery
	comprobantes        *factapp.Comprobantes
	documentos          *factapp.Documentos
	consulta            *factapp.Consulta
	resumenes           *factapp.Resumenes
	reportes            *factapp.Reportes
	datosPersonales     DatosPersonalesStore
	consultaRUC         ConsultaRUCAdmin
	catalogos           *postgres.CatalogosPlataforma
	perfiles            *postgres.PerfilesRepository
	padronCarga         *postgres.PadronCarga
	tributario          *postgres.TributarioRepository
	tareas              *postgres.TareasRepository
	passwordVerif       *postgres.PasswordVerificacionRepository
	credenciales        *factapp.CredencialesSunat
	apiKeys             APIKeysStore
	solicitudes         *plataformaapp.Service
	solicitudesUsuario  SolicitudUsuarioStore
	empresas            EmpresaFinder
	platformAdmins      PlatformAdminStore
	plataforma          PlataformaStore
	webhooks            *webhooks.Service
	auditoriaPlataforma AuditoriaPlataformaStore
	notificaciones      *notificaciones.Service
	frontendURL         string
	uso                 platformauth.UsoStore
	metrics             MetricsStore

	rateLimiter           RateLimiter
	rateLimitPerMin       int
	publicRateLimitPerMin int
	loginRateLimitPerMin  int
}

func NewAPIHandler(deps Dependencies) http.Handler {
	api := &API{
		gestion: deps.Gestion, usuarios: deps.Usuarios, sessions: deps.Sessions,
		emisor: deps.Emisor, query: deps.Query, comprobantes: deps.Comprobantes,
		documentos: deps.Documentos, consulta: deps.Consulta, resumenes: deps.Resumenes,
		reportes: deps.Reportes, credenciales: deps.Credenciales,
		datosPersonales:     deps.DatosPersonales,
		consultaRUC:         deps.ConsultaRUC,
		catalogos:           deps.Catalogos,
		perfiles:            deps.Perfiles,
		padronCarga:         deps.PadronCarga,
		tributario:          deps.Tributario,
		tareas:              deps.Tareas,
		passwordVerif:       deps.PasswordVerificaciones,
		apiKeys:             deps.APIKeys,
		solicitudes:         deps.Solicitudes,
		solicitudesUsuario:  deps.SolicitudesUsuario,
		empresas:            deps.Empresas,
		platformAdmins:      deps.PlatformAdmins,
		plataforma:          deps.Plataforma,
		webhooks:            deps.Webhooks,
		auditoriaPlataforma: deps.AuditoriaPlataforma,
		notificaciones:      deps.Notificaciones,
		frontendURL:         deps.FrontendURL,
		uso:                 deps.Uso,
		metrics:             deps.Metrics,
		rateLimiter:         deps.RateLimiter, rateLimitPerMin: deps.RateLimitPerMin,
		publicRateLimitPerMin: deps.PublicRateLimitPerMin, loginRateLimitPerMin: deps.LoginRateLimitPerMin,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", api.health)
	mux.Handle("POST /api/v1/auth/login", api.limitByIP("login", api.loginRateLimitPerMin, http.HandlerFunc(api.login)))
	mux.Handle("POST /api/v1/publico/password/olvide",
		api.limitByIP("password", api.loginRateLimitPerMin, http.HandlerFunc(api.olvidePassword)))
	mux.Handle("GET /api/v1/publico/password/restablecer/{token}",
		api.limitByIP("password", api.loginRateLimitPerMin, http.HandlerFunc(api.consultarRestablecerPassword)))
	mux.Handle("POST /api/v1/publico/password/restablecer",
		api.limitByIP("password", api.loginRateLimitPerMin, http.HandlerFunc(api.restablecerPassword)))
	mux.Handle("POST /api/v1/publico/consulta", api.limitByIP("public", api.publicRateLimitPerMin, http.HandlerFunc(api.consultaPublica)))
	mux.Handle("GET /api/v1/publico/comprobantes/{id}/pdf", api.limitByIP("public", api.publicRateLimitPerMin, http.HandlerFunc(api.descargarPDFPublico)))
	mux.Handle("GET /api/v1/publico/comprobantes/{id}/xml", api.limitByIP("public", api.publicRateLimitPerMin, http.HandlerFunc(api.descargarXMLPublico)))
	mux.Handle("GET /api/v1/publico/regimenes", api.limitByIP("public", api.publicRateLimitPerMin, http.HandlerFunc(api.regimenesPublicos)))
	mux.Handle("POST /api/v1/solicitudes-acceso",
		api.limitByIP("solicitud", api.publicRateLimitPerMin, http.HandlerFunc(api.crearSolicitudAcceso)))
	mux.Handle("POST /api/v1/solicitudes-acceso/verificar",
		api.limitByIP("solicitud", api.publicRateLimitPerMin, http.HandlerFunc(api.verificarCorreoSolicitud)))
	mux.Handle("POST /api/v1/solicitudes-desarrollador",
		api.limitByIP("solicitud", api.publicRateLimitPerMin, http.HandlerFunc(api.crearSolicitudDesarrollador)))
	mux.Handle("GET /api/v1/invitaciones/{token}",
		api.limitByIP("invitacion", api.publicRateLimitPerMin, http.HandlerFunc(api.consultarInvitacion)))
	mux.Handle("POST /api/v1/invitaciones/{token}",
		api.limitByIP("invitacion", api.publicRateLimitPerMin, http.HandlerFunc(api.aceptarInvitacion)))

	todos := []string{
		platformauth.RolAdministrador, platformauth.RolCajero,
		platformauth.RolDesarrollador, platformauth.RolSuperadmin,
	}
	tenant := []string{
		platformauth.RolAdministrador, platformauth.RolCajero,
	}
	admins := []string{platformauth.RolAdministrador}
	developers := []string{platformauth.RolDesarrollador}
	superadmins := []string{platformauth.RolSuperadmin}
	// Consulta RUC: decisión del dueño de la plataforma, también la administra
	// el rol administrador (control total; cada cambio queda auditado).
	consultaRUC := []string{platformauth.RolSuperadmin, platformauth.RolAdministrador}
	docs := []string{platformauth.RolAdministrador, platformauth.RolDesarrollador, platformauth.RolSuperadmin}

	session := func(roles ...string) func(http.HandlerFunc) http.Handler {
		return func(handler http.HandlerFunc) http.Handler {
			return api.sessionAuth(roles, handler)
		}
	}
	authOnly := platformauth.Authenticate(api.lookupSession)
	sinLimite := func(roles ...string) func(http.HandlerFunc) http.Handler {
		return func(handler http.HandlerFunc) http.Handler {
			return api.sessionSinLimite(authOnly, roles, handler)
		}
	}
	apiOrSession := func(scope string, roles ...string) func(http.HandlerFunc) http.Handler {
		return func(handler http.HandlerFunc) http.Handler {
			return api.authz(scope, roles, handler)
		}
	}
	apiKeyOnly := func(scope string) func(http.HandlerFunc) http.Handler {
		return func(handler http.HandlerFunc) http.Handler {
			return api.authzKeyOnly(scope, handler)
		}
	}

	mux.Handle("POST /api/v1/auth/logout", sinLimite(todos...)(api.logout))
	mux.Handle("GET /api/v1/auth/me", sinLimite(todos...)(api.me))
	mux.Handle("PATCH /api/v1/auth/me", session(todos...)(api.actualizarPerfil))
	mux.Handle("GET /api/v1/auth/me/perfil", sinLimite(todos...)(api.obtenerPerfil))
	mux.Handle("PUT /api/v1/auth/me/perfil", session(todos...)(api.guardarPerfil))
	mux.Handle("POST /api/v1/auth/password", session(todos...)(api.cambiarPassword))
	mux.Handle("POST /api/v1/auth/password/confirmar", session(todos...)(api.confirmarCambioPassword))
	mux.Handle("GET /api/openapi.json", session(docs...)(api.openapi))

	mux.Handle("POST /api/v1/comprobantes",
		apiOrSession(platformauth.ScopeComprobantesWrite, tenant...)(api.emitirComprobante))
	// Líneas libres: solo integraciones, sin producto ni stock. La UI de caja
	// sigue emitiendo contra el catálogo.
	mux.Handle("POST /api/v1/comprobantes/libre",
		apiKeyOnly(platformauth.ScopeComprobantesWrite)(api.emitirComprobanteLibre))
	mux.Handle("GET /api/v1/comprobantes/{id}",
		apiOrSession(platformauth.ScopeComprobantesRead, tenant...)(api.obtenerComprobante))
	mux.Handle("GET /api/v1/comprobantes/{id}/pdf",
		apiOrSession(platformauth.ScopeComprobantesRead, tenant...)(api.descargarPDFComprobante))
	mux.Handle("GET /api/v1/comprobantes/{id}/xml",
		apiOrSession(platformauth.ScopeComprobantesRead, tenant...)(api.descargarXMLComprobante))
	mux.Handle("GET /api/v1/comprobantes/{id}/cdr",
		apiOrSession(platformauth.ScopeComprobantesRead, tenant...)(api.descargarCDRComprobante))
	mux.Handle("GET /api/v1/comprobantes",
		apiOrSession(platformauth.ScopeComprobantesRead, tenant...)(api.listarComprobantes))
	mux.Handle("POST /api/v1/comprobantes/{id}/reenviar", session(admins...)(api.reenviarComprobante))
	mux.Handle("POST /api/v1/comprobantes/{id}/baja", session(admins...)(api.solicitarBajaComprobante))
	mux.Handle("POST /api/v1/comprobantes/{id}/nota-credito", session(admins...)(api.emitirNotaCredito))

	// Periodos tributarios: apoyo a la declaración mensual (solo estimaciones).
	mux.Handle("GET /api/v1/periodos", session(admins...)(api.listarPeriodos))
	mux.Handle("GET /api/v1/periodos/registro-ventas.csv", session(admins...)(api.registroVentasCSV))
	mux.Handle("PUT /api/v1/periodos/{periodo}", session(admins...)(api.guardarPeriodo))
	mux.Handle("POST /api/v1/periodos/{periodo}/cerrar", session(admins...)(api.cerrarPeriodo))
	mux.Handle("GET /api/v1/empresas/me/reglas", session(tenant...)(api.reglasEmpresa))
	mux.Handle("GET /api/v1/tareas", session(todos...)(api.listarTareas))

	mux.Handle("POST /api/v1/resumenes", session(admins...)(api.generarResumen))
	mux.Handle("GET /api/v1/resumenes", session(admins...)(api.listarResumenes))
	mux.Handle("GET /api/v1/resumenes/{id}", session(admins...)(api.obtenerResumen))
	mux.Handle("GET /api/v1/reportes/ventas", session(admins...)(api.reporteVentasJSON))
	mux.Handle("GET /api/v1/reportes/ventas.csv", session(admins...)(api.reporteVentasCSV))
	mux.Handle("GET /api/v1/configuracion/catalogo", session(admins...)(api.getConfigCatalogo))
	mux.Handle("PATCH /api/v1/configuracion/catalogo", session(admins...)(api.patchConfigCatalogo))

	mux.Handle("POST /api/v1/clientes",
		apiOrSession(platformauth.ScopeClientesWrite, tenant...)(api.crearCliente))
	mux.Handle("GET /api/v1/clientes",
		apiOrSession(platformauth.ScopeClientesRead, tenant...)(api.listarClientes))
	// Buscar nombre y estado del documento del cliente (gasta cupo de las APIs:
	// solo con sesión, no con API keys).
	mux.Handle("GET /api/v1/clientes/consulta-documento", session(tenant...)(api.consultarDocumentoCliente))
	mux.Handle("GET /api/v1/clientes/{id}",
		apiOrSession(platformauth.ScopeClientesRead, tenant...)(api.obtenerCliente))
	mux.Handle("PATCH /api/v1/clientes/{id}",
		apiOrSession(platformauth.ScopeClientesWrite, tenant...)(api.actualizarCliente))

	// Derechos ARCO del titular (Ley 29733): solo el administrador, desde el panel.
	mux.Handle("GET /api/v1/clientes/{id}/datos-personales", session(admins...)(api.exportarDatosCliente))
	mux.Handle("POST /api/v1/clientes/{id}/anonimizar", session(admins...)(api.anonimizarCliente))

	mux.Handle("GET /api/v1/auditoria", session(admins...)(api.listarAuditoria))
	mux.Handle("GET /api/v1/empresas/me", session(admins...)(api.obtenerEmpresa))
	mux.Handle("GET /api/v1/empresas/me/logo", session(tenant...)(api.obtenerLogoEmpresa))
	mux.Handle("PUT /api/v1/empresas/me/logo", session(admins...)(api.guardarLogoEmpresa))
	mux.Handle("PATCH /api/v1/empresas/me", session(admins...)(api.actualizarEmpresa))
	mux.Handle("GET /api/v1/empresas/me/sunat", session(admins...)(api.obtenerCredencialesSunat))
	mux.Handle("PUT /api/v1/empresas/me/sunat", session(admins...)(api.guardarCredencialesSunat))
	mux.Handle("DELETE /api/v1/empresas/me/sunat", session(admins...)(api.eliminarCredencialesSunat))

	// Portal de desarrolladores: la administración de keys no es del admin.
	mux.Handle("GET /api/v1/api-keys", session(developers...)(api.listarAPIKeys))
	mux.Handle("POST /api/v1/api-keys", session(developers...)(api.crearAPIKey))
	mux.Handle("DELETE /api/v1/api-keys/{id}", session(developers...)(api.desactivarAPIKey))
	mux.Handle("GET /api/v1/api-keys/{id}/webhook", session(developers...)(api.obtenerWebhook))
	mux.Handle("PUT /api/v1/api-keys/{id}/webhook", session(developers...)(api.guardarWebhook))
	mux.Handle("DELETE /api/v1/api-keys/{id}/webhook", session(developers...)(api.eliminarWebhook))
	mux.Handle("GET /api/v1/api-keys/{id}/webhook/deliveries", session(developers...)(api.listarEntregasWebhook))
	mux.Handle("POST /api/v1/api-keys/{id}/webhook/probar", session(developers...)(api.probarWebhook))
	mux.Handle("GET /api/v1/developers/usage", session(developers...)(api.obtenerConsumo))

	// Plataforma: solo superadmin.
	mux.Handle("GET /api/v1/plataforma/solicitudes", session(superadmins...)(api.listarSolicitudesAcceso))
	mux.Handle("POST /api/v1/plataforma/solicitudes/{id}/aprobar", session(superadmins...)(api.aprobarSolicitudAcceso))
	mux.Handle("POST /api/v1/plataforma/solicitudes/{id}/rechazar", session(superadmins...)(api.rechazarSolicitudAcceso))
	mux.Handle("GET /api/v1/plataforma/empresas", session(superadmins...)(api.listarEmpresasPlataforma))
	mux.Handle("PATCH /api/v1/plataforma/empresas/{id}", session(superadmins...)(api.actualizarEmpresaPlataforma))
	mux.Handle("GET /api/v1/plataforma/usuarios", session(superadmins...)(api.listarUsuariosPlataforma))
	mux.Handle("PATCH /api/v1/plataforma/usuarios/{id}", session(superadmins...)(api.actualizarUsuarioPlataforma))
	mux.Handle("POST /api/v1/plataforma/usuarios/{id}/reset-password", session(superadmins...)(api.resetPasswordUsuarioPlataforma))
	mux.Handle("GET /api/v1/plataforma/auditoria", session(superadmins...)(api.listarAuditoriaPlataforma))
	mux.Handle("GET /api/v1/plataforma/catalogos-sunat", session(superadmins...)(api.listarCatalogoSunat))
	mux.Handle("POST /api/v1/plataforma/catalogos-sunat", session(superadmins...)(api.crearItemCatalogoSunat))
	mux.Handle("PATCH /api/v1/plataforma/catalogos-sunat/{catalogo}/{codigo}", session(superadmins...)(api.actualizarItemCatalogoSunat))
	mux.Handle("DELETE /api/v1/plataforma/catalogos-sunat/{catalogo}/{codigo}", session(superadmins...)(api.eliminarItemCatalogoSunat))
	mux.Handle("GET /api/v1/plataforma/parametros", session(superadmins...)(api.listarParametros))
	mux.Handle("GET /api/v1/plataforma/regimenes", session(superadmins...)(api.listarRegimenes))
	mux.Handle("PUT /api/v1/plataforma/regimenes/{codigo}", session(superadmins...)(api.actualizarRegimen))
	mux.Handle("GET /api/v1/plataforma/cronograma", session(superadmins...)(api.obtenerCronograma))
	mux.Handle("PUT /api/v1/plataforma/cronograma/{anio}", session(superadmins...)(api.guardarCronograma))
	mux.Handle("PATCH /api/v1/plataforma/parametros/{clave}", session(superadmins...)(api.actualizarParametro))
	mux.Handle("GET /api/v1/catalogos-sunat", session(todos...)(api.catalogosSunatHabilitados))
	mux.Handle("GET /api/v1/usuarios/limite-cajeros", session(admins...)(api.limiteCajerosEmpresa))
	mux.Handle("GET /api/v1/plataforma/consulta-ruc", session(consultaRUC...)(api.obtenerConsultaRUC))
	mux.Handle("PATCH /api/v1/plataforma/consulta-ruc/proveedores/{id}", session(consultaRUC...)(api.actualizarProveedorRUC))
	mux.Handle("POST /api/v1/plataforma/consulta-ruc/probar", session(consultaRUC...)(api.probarConsultaRUC))
	mux.Handle("GET /api/v1/plataforma/padron", sinLimite(consultaRUC...)(api.estadoPadronCarga))
	mux.Handle("POST /api/v1/plataforma/padron/descargar", session(consultaRUC...)(api.descargarPadron))
	mux.Handle("POST /api/v1/plataforma/padron/subir", session(consultaRUC...)(api.subirPadron))
	mux.Handle("POST /api/v1/plataforma/solicitudes/{id}/verificacion-ruc", session(superadmins...)(api.verificarRUCManual))

	// Solicitudes de desarrollador: las gestiona el admin del tenant.
	mux.Handle("GET /api/v1/solicitudes-desarrollador", session(admins...)(api.listarSolicitudesDesarrollador))
	mux.Handle("POST /api/v1/solicitudes-desarrollador/{id}/aprobar", session(admins...)(api.aprobarSolicitudDesarrollador))
	mux.Handle("POST /api/v1/solicitudes-desarrollador/{id}/rechazar", session(admins...)(api.rechazarSolicitudDesarrollador))

	mux.Handle("POST /api/v1/usuarios", session(admins...)(api.crearUsuario))
	mux.Handle("GET /api/v1/usuarios", session(admins...)(api.listarUsuarios))
	mux.Handle("PATCH /api/v1/usuarios", session(admins...)(api.actualizarUsuario))

	mux.Handle("POST /api/v1/series", session(admins...)(api.crearSerie))
	// Lectura para cualquier usuario de la empresa: el cajero elige la serie al
	// emitir y una API key necesita conocer las series disponibles.
	mux.Handle("GET /api/v1/series", apiOrSession("", tenant...)(api.listarSeries))
	mux.Handle("PATCH /api/v1/series", session(admins...)(api.actualizarSerie))

	mux.Handle("POST /api/v1/productos/carga-masiva/preview", session(admins...)(api.previewCargaMasiva))
	mux.Handle("POST /api/v1/productos/carga-masiva/confirmar", session(admins...)(api.confirmarCargaMasiva))
	mux.Handle("POST /api/v1/productos/carga-masiva", session(admins...)(api.cargaMasivaProductos))
	mux.Handle("POST /api/v1/productos",
		apiOrSession(platformauth.ScopeCatalogoWrite, admins...)(api.crearProducto))
	mux.Handle("PATCH /api/v1/productos/{id}",
		apiOrSession(platformauth.ScopeCatalogoWrite, admins...)(api.actualizarProducto))
	mux.Handle("POST /api/v1/productos/{id}/ajustes-stock", session(admins...)(api.ajustarStockProducto))
	mux.Handle("GET /api/v1/productos/{id}/movimientos", session(admins...)(api.listarMovimientosProducto))
	mux.Handle("GET /api/v1/productos/{id}/dependencias", session(admins...)(api.dependenciasProducto))
	mux.Handle("DELETE /api/v1/productos/{id}", session(admins...)(api.eliminarProducto))
	mux.Handle("GET /api/v1/productos",
		apiOrSession(platformauth.ScopeCatalogoRead, tenant...)(api.listarProductos))
	mux.Handle("GET /api/v1/productos/{id}",
		apiOrSession(platformauth.ScopeCatalogoRead, tenant...)(api.obtenerProducto))

	return withCORS(deps.CORSOrigins, mux)
}

func (a *API) lookupSession(ctx context.Context, token string) (platformauth.User, error) {
	session, err := a.sessions.Get(ctx, token)
	if err != nil {
		return platformauth.User{}, err
	}
	if session == nil {
		return platformauth.User{}, platformauth.ErrSessionNotFound
	}
	if session.Scope == "platform" {
		if a.platformAdmins == nil {
			return platformauth.User{}, platformauth.ErrSessionNotFound
		}
		admin, err := a.platformAdmins.ObtenerPorID(ctx, session.UserID)
		if err != nil {
			return platformauth.User{}, err
		}
		if admin == nil || !admin.Activo {
			_ = a.sessions.Delete(ctx, token)
			return platformauth.User{}, platformauth.ErrSessionNotFound
		}
		return platformauth.User{
			ID: admin.ID, Rol: platformauth.RolSuperadmin,
		}, nil
	}
	// Redis solo dice que el token existe. El estado y el rol se leen de la
	// base en cada petición: así desactivar a alguien o cambiarle el rol tiene
	// efecto inmediato y no al vencer la sesión (8 h).
	usuario, err := a.usuarios.Obtener(ctx, session.EmpresaID, session.UserID)
	if errors.Is(err, gestiondomain.ErrNoEncontrado) || (err == nil && !usuario.Activo) {
		_ = a.sessions.Delete(ctx, token)
		return platformauth.User{}, platformauth.ErrSessionNotFound
	}
	if err != nil {
		return platformauth.User{}, err
	}
	return platformauth.User{ID: usuario.ID, EmpresaID: usuario.EmpresaID, Rol: string(usuario.Rol)}, nil
}

func (a *API) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	email := gestiondomain.NormalizarEmail(input.Email)
	if a.platformAdmins != nil {
		admin, err := a.platformAdmins.ObtenerPorEmail(r.Context(), email)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		if admin != nil {
			if !admin.Activo || platformauth.VerifyPassword(admin.PasswordHash, input.Password) != nil {
				writeError(w, http.StatusUnauthorized, "credenciales invalidas")
				return
			}
			token, err := redis.GenerateToken()
			if err != nil {
				writeDomainError(w, err)
				return
			}
			if err := a.sessions.Create(r.Context(), token, redis.SessionData{
				UserID: admin.ID, Rol: platformauth.RolSuperadmin, Scope: "platform",
			}); err != nil {
				writeDomainError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"token": token})
			return
		}
	}
	usuario, err := a.usuarios.ObtenerPorEmail(r.Context(), email)
	if errors.Is(err, gestiondomain.ErrNoEncontrado) {
		writeError(w, http.StatusUnauthorized, "credenciales invalidas")
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if !usuario.Activo {
		a.registrarLogin(r, usuario, gestiondomain.AccionLoginFallido, "usuario inactivo")
		writeError(w, http.StatusUnauthorized, "credenciales invalidas")
		return
	}
	if err := platformauth.VerifyPassword(usuario.PasswordHash, input.Password); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			a.registrarLogin(r, usuario, gestiondomain.AccionLoginFallido, "contraseña incorrecta")
			writeError(w, http.StatusUnauthorized, "credenciales invalidas")
		} else {
			writeDomainError(w, err)
		}
		return
	}
	empresa, err := a.gestion.ObtenerEmpresa(r.Context(), usuario.EmpresaID)
	if errors.Is(err, gestiondomain.ErrNoEncontrado) {
		writeError(w, http.StatusUnauthorized, "credenciales invalidas")
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if !empresa.Activa {
		a.registrarLogin(r, usuario, gestiondomain.AccionLoginFallido, "empresa inactiva")
		writeError(w, http.StatusUnauthorized, "credenciales invalidas")
		return
	}
	token, err := redis.GenerateToken()
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if err := a.sessions.Create(r.Context(), token, redis.SessionData{
		UserID: usuario.ID, EmpresaID: usuario.EmpresaID, Rol: string(usuario.Rol),
	}); err != nil {
		writeDomainError(w, err)
		return
	}
	a.registrarLogin(r, usuario, gestiondomain.AccionLogin, "")
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	user, _ := platformauth.UserFromContext(r.Context())
	if err := a.sessions.Delete(r.Context(), user.Token); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	current, _ := platformauth.UserFromContext(r.Context())
	if current.Rol == platformauth.RolSuperadmin && current.EmpresaID == "" {
		if a.platformAdmins == nil {
			writeError(w, http.StatusInternalServerError, "error interno")
			return
		}
		admin, err := a.platformAdmins.ObtenerPorID(r.Context(), current.ID)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		if admin == nil {
			writeError(w, http.StatusUnauthorized, "no autorizado")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"usuario": platformAdminResponse(*admin),
			"empresa": nil,
			"rol":     platformauth.RolSuperadmin,
		})
		return
	}
	usuario, err := a.usuarios.Obtener(r.Context(), current.EmpresaID, current.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	empresa, err := a.gestion.ObtenerEmpresa(r.Context(), current.EmpresaID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"usuario": usuarioResponse(usuario),
		"empresa": empresaResponse(empresa),
		"rol":     usuario.Rol,
	})
}

func (a *API) obtenerEmpresa(w http.ResponseWriter, r *http.Request) {
	current, _ := platformauth.UserFromContext(r.Context())
	empresa, err := a.gestion.ObtenerEmpresa(r.Context(), current.EmpresaID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeEmpresaAdmin(w, r, a, empresa)
}

func (a *API) actualizarEmpresa(w http.ResponseWriter, r *http.Request) {
	var input struct {
		RUC             *string `json:"ruc"`
		RazonSocial     *string `json:"razon_social"`
		DomicilioFiscal *string `json:"domicilio_fiscal"`
		Regimen         *string `json:"regimen"`
		Activa          *bool   `json:"activa"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	empresa, err := a.gestion.ActualizarEmpresaMe(r.Context(), current.EmpresaID, gestionapp.ActualizarEmpresaInput{
		ActorID: current.ID,
		RUC:     input.RUC, RazonSocial: input.RazonSocial, DomicilioFiscal: input.DomicilioFiscal,
		Regimen: input.Regimen, Activa: input.Activa,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeEmpresaAdmin(w, r, a, empresa)
}

func (a *API) crearSerie(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Tipo      gestiondomain.TipoSerie `json:"tipo"`
		Serie     string                  `json:"serie"`
		Siguiente int64                   `json:"siguiente"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	serie, err := a.gestion.CrearSerie(r.Context(), current.EmpresaID, gestionapp.CrearSerieInput(input))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, serieResponse(serie))
}

func (a *API) listarSeries(w http.ResponseWriter, r *http.Request) {
	current, _ := platformauth.UserFromContext(r.Context())
	series, err := a.gestion.ListarSeries(r.Context(), current.EmpresaID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	response := make([]any, 0, len(series))
	for _, serie := range series {
		response = append(response, serieResponse(serie))
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *API) actualizarSerie(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Tipo      gestiondomain.TipoSerie `json:"tipo"`
		Serie     string                  `json:"serie"`
		Siguiente *int64                  `json:"siguiente"`
		Activa    *bool                   `json:"activa"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	serie, err := a.gestion.ActualizarSerie(r.Context(), current.EmpresaID, input.Tipo, input.Serie, gestionapp.ActualizarSerieInput{
		Siguiente: input.Siguiente, Activa: input.Activa,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, serieResponse(serie))
}

// writeEmpresaAdmin responde la empresa con lo que la pantalla de edición
// necesita saber: si el RUC todavía se puede corregir.
func writeEmpresaAdmin(w http.ResponseWriter, r *http.Request, a *API, empresa gestiondomain.Empresa) {
	editable, err := a.gestion.RUCEditable(r.Context(), empresa.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	response := empresaResponse(empresa)
	response["ruc_editable"] = editable
	writeJSON(w, http.StatusOK, response)
}

func empresaResponse(empresa gestiondomain.Empresa) map[string]any {
	return map[string]any{
		"id": empresa.ID, "ruc": empresa.RUC, "razon_social": empresa.RazonSocial,
		"domicilio_fiscal": empresa.DomicilioFiscal, "regimen": empresa.Regimen,
		"activa": empresa.Activa, "creado_en": empresa.CreadoEn,
	}
}

func serieResponse(serie gestiondomain.Serie) map[string]any {
	return map[string]any{
		"empresa_id": serie.EmpresaID, "tipo": serie.Tipo, "serie": serie.Serie,
		"siguiente": serie.Siguiente, "activa": serie.Activa,
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "json invalido")
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "json invalido")
		return false
	}
	return true
}

func writeDomainError(w http.ResponseWriter, err error) {
	switch {
	case esLimiteCajeros(err):
		writeError(w, http.StatusConflict, mensajeLimiteCajeros(err))
	case errors.Is(err, gestiondomain.ErrInvalido):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, gestiondomain.ErrNoEncontrado):
		writeError(w, http.StatusNotFound, "recurso no encontrado")
	case errors.Is(err, gestiondomain.ErrConflicto):
		writeError(w, http.StatusConflict, "recurso duplicado")
	case errors.Is(err, gestiondomain.ErrNoPermitido):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, facturaciondomain.ErrStockInsuficiente):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "error interno")
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
