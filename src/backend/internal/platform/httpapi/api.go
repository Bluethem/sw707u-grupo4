package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/redis"
	factapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/app"
	facturaciondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	gestionapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/app"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"golang.org/x/crypto/bcrypt"
)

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
	Credenciales *factapp.CredencialesSunat
	APIKeys      APIKeysStore
	CORSOrigins  []string

	RateLimiter           RateLimiter
	RateLimitPerMin       int
	PublicRateLimitPerMin int
	LoginRateLimitPerMin  int
}

type API struct {
	gestion      *gestionapp.Service
	usuarios     gestionapp.UsuarioRepository
	sessions     SessionStore
	emisor       *factapp.Emisor
	query        ports.ComprobanteQuery
	comprobantes *factapp.Comprobantes
	documentos   *factapp.Documentos
	consulta     *factapp.Consulta
	resumenes    *factapp.Resumenes
	reportes     *factapp.Reportes
	credenciales *factapp.CredencialesSunat
	apiKeys      APIKeysStore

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
		apiKeys:     deps.APIKeys,
		rateLimiter: deps.RateLimiter, rateLimitPerMin: deps.RateLimitPerMin,
		publicRateLimitPerMin: deps.PublicRateLimitPerMin, loginRateLimitPerMin: deps.LoginRateLimitPerMin,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", api.health)
	mux.Handle("POST /api/v1/auth/login", api.limitByIP("login", api.loginRateLimitPerMin, http.HandlerFunc(api.login)))
	mux.Handle("POST /api/v1/publico/consulta", api.limitByIP("public", api.publicRateLimitPerMin, http.HandlerFunc(api.consultaPublica)))
	mux.Handle("GET /api/v1/publico/comprobantes/{id}/pdf", api.limitByIP("public", api.publicRateLimitPerMin, http.HandlerFunc(api.descargarPDFPublico)))
	mux.Handle("GET /api/v1/publico/comprobantes/{id}/xml", api.limitByIP("public", api.publicRateLimitPerMin, http.HandlerFunc(api.descargarXMLPublico)))

	authOnly := platformauth.Authenticate(api.lookupSession)
	authenticated := func(handler http.Handler) http.Handler {
		return api.authenticate(authOnly, api.limitByEmpresa("api", api.rateLimitPerMin, handler))
	}
	admin := func(handler http.HandlerFunc) http.Handler {
		return authenticated(platformauth.RequireRole(platformauth.RolAdministrador)(handler))
	}
	sessionAdmin := func(handler http.HandlerFunc) http.Handler {
		return authOnly(api.limitByEmpresa("api", api.rateLimitPerMin, platformauth.RequireRole(platformauth.RolAdministrador)(handler)))
	}
	mux.Handle("POST /api/v1/auth/logout", authenticated(http.HandlerFunc(api.logout)))
	mux.Handle("GET /api/v1/auth/me", authenticated(http.HandlerFunc(api.me)))
	mux.Handle("PATCH /api/v1/auth/me", authenticated(http.HandlerFunc(api.actualizarPerfil)))
	mux.Handle("POST /api/v1/auth/password", authenticated(http.HandlerFunc(api.cambiarPassword)))
	mux.Handle("POST /api/v1/comprobantes", authenticated(http.HandlerFunc(api.emitirComprobante)))
	mux.Handle("GET /api/v1/comprobantes/{id}", authenticated(http.HandlerFunc(api.obtenerComprobante)))
	mux.Handle("GET /api/v1/comprobantes/{id}/pdf", authenticated(http.HandlerFunc(api.descargarPDFComprobante)))
	mux.Handle("GET /api/v1/comprobantes/{id}/xml", authenticated(http.HandlerFunc(api.descargarXMLComprobante)))
	mux.Handle("GET /api/v1/comprobantes/{id}/cdr", authenticated(http.HandlerFunc(api.descargarCDRComprobante)))
	mux.Handle("GET /api/v1/comprobantes", authenticated(http.HandlerFunc(api.listarComprobantes)))
	mux.Handle("POST /api/v1/comprobantes/{id}/reenviar", admin(api.reenviarComprobante))
	mux.Handle("POST /api/v1/comprobantes/{id}/baja", admin(api.solicitarBajaComprobante))
	mux.Handle("POST /api/v1/resumenes", admin(api.generarResumen))
	mux.Handle("GET /api/v1/resumenes", admin(api.listarResumenes))
	mux.Handle("GET /api/v1/resumenes/{id}", admin(api.obtenerResumen))
	mux.Handle("GET /api/v1/reportes/ventas", admin(api.reporteVentasJSON))
	mux.Handle("GET /api/v1/reportes/ventas.csv", admin(api.reporteVentasCSV))
	mux.Handle("GET /api/v1/configuracion/catalogo", admin(api.getConfigCatalogo))
	mux.Handle("PATCH /api/v1/configuracion/catalogo", admin(api.patchConfigCatalogo))
	mux.Handle("POST /api/v1/clientes", authenticated(http.HandlerFunc(api.crearCliente)))
	mux.Handle("GET /api/v1/clientes", authenticated(http.HandlerFunc(api.listarClientes)))
	mux.Handle("GET /api/v1/clientes/{id}", authenticated(http.HandlerFunc(api.obtenerCliente)))
	mux.Handle("PATCH /api/v1/clientes/{id}", authenticated(http.HandlerFunc(api.actualizarCliente)))
	mux.Handle("GET /api/v1/auditoria", admin(api.listarAuditoria))
	mux.Handle("GET /api/v1/empresas/me", admin(api.obtenerEmpresa))
	mux.Handle("PATCH /api/v1/empresas/me", admin(api.actualizarEmpresa))
	mux.Handle("GET /api/v1/empresas/me/sunat", sessionAdmin(api.obtenerCredencialesSunat))
	mux.Handle("PUT /api/v1/empresas/me/sunat", sessionAdmin(api.guardarCredencialesSunat))
	mux.Handle("DELETE /api/v1/empresas/me/sunat", sessionAdmin(api.eliminarCredencialesSunat))
	mux.Handle("GET /api/v1/api-keys", sessionAdmin(api.listarAPIKeys))
	mux.Handle("POST /api/v1/api-keys", sessionAdmin(api.crearAPIKey))
	mux.Handle("DELETE /api/v1/api-keys/{id}", sessionAdmin(api.desactivarAPIKey))
	mux.Handle("POST /api/v1/usuarios", admin(api.crearUsuario))
	mux.Handle("GET /api/v1/usuarios", admin(api.listarUsuarios))
	mux.Handle("PATCH /api/v1/usuarios", admin(api.actualizarUsuario))
	mux.Handle("POST /api/v1/series", admin(api.crearSerie))
	// Lectura para cualquier usuario autenticado: el cajero elige la serie al emitir.
	mux.Handle("GET /api/v1/series", authenticated(http.HandlerFunc(api.listarSeries)))
	mux.Handle("PATCH /api/v1/series", admin(api.actualizarSerie))
	mux.Handle("POST /api/v1/productos/carga-masiva/preview", admin(api.previewCargaMasiva))
	mux.Handle("POST /api/v1/productos/carga-masiva/confirmar", admin(api.confirmarCargaMasiva))
	mux.Handle("POST /api/v1/productos/carga-masiva", admin(api.cargaMasivaProductos))
	mux.Handle("POST /api/v1/productos", admin(api.crearProducto))
	mux.Handle("PATCH /api/v1/productos/{id}", admin(api.actualizarProducto))
	mux.Handle("POST /api/v1/productos/{id}/ajustes-stock", admin(api.ajustarStockProducto))
	mux.Handle("GET /api/v1/productos/{id}/movimientos", admin(api.listarMovimientosProducto))
	mux.Handle("GET /api/v1/productos/{id}/dependencias", admin(api.dependenciasProducto))
	mux.Handle("DELETE /api/v1/productos/{id}", admin(api.eliminarProducto))
	mux.Handle("GET /api/v1/productos", authenticated(http.HandlerFunc(api.listarProductos)))
	mux.Handle("GET /api/v1/productos/{id}", authenticated(http.HandlerFunc(api.obtenerProducto)))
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
	usuario, err := a.usuarios.ObtenerPorEmail(r.Context(), gestiondomain.NormalizarEmail(input.Email))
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
