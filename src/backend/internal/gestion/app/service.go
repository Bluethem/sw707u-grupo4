package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type EmpresaRepository interface {
	Crear(context.Context, domain.Empresa) (domain.Empresa, error)
	Obtener(context.Context, string) (domain.Empresa, error)
	Actualizar(context.Context, domain.Empresa) (domain.Empresa, error)
	// TieneComprobantes indica si la empresa ya emitió algún comprobante.
	TieneComprobantes(context.Context, string) (bool, error)
}

type SerieRepository interface {
	Crear(context.Context, domain.Serie) (domain.Serie, error)
	Obtener(context.Context, string, domain.TipoSerie, string) (domain.Serie, error)
	Listar(context.Context, string) ([]domain.Serie, error)
	Actualizar(context.Context, domain.Serie) (domain.Serie, error)
}

type ClienteRepository interface {
	Crear(context.Context, domain.Cliente) (domain.Cliente, error)
	Obtener(context.Context, string, string) (domain.Cliente, error)
	Listar(context.Context, string, ListarClientesFilter) ([]domain.Cliente, int, error)
	Actualizar(context.Context, domain.Cliente) (domain.Cliente, error)
}

type ListarClientesFilter struct {
	Q      string
	Activo *bool
	Limit  int
	Offset int
}

type DependenciaComprobante struct {
	ID     string
	Tipo   string
	Serie  string
	Numero int64
	Estado string
}

type ProductoAlta struct {
	Producto     domain.Producto
	StockInicial *int64
}

type ProductoRepository interface {
	Crear(context.Context, domain.Producto, *int64) (domain.Producto, error)
	CrearLote(context.Context, []ProductoAlta) error
	Obtener(context.Context, string, string) (ProductoDetalle, error)
	Listar(context.Context, string, ListarProductosFilter) ([]ProductoDetalle, int, error)
	Actualizar(context.Context, domain.Producto) (domain.Producto, error)
	DependenciasComprobantes(ctx context.Context, empresaID, productoID string) ([]DependenciaComprobante, error)
	Eliminar(ctx context.Context, empresaID, productoID string) error
}

type StockInventarioRepository interface {
	AjustarStock(
		context.Context, string, string, string, string, int64, string,
	) (AjustarStockResult, error)
	ListarMovimientos(context.Context, string, string, int, int) ([]domain.StockMovimiento, int, error)
}

// LimitesCatalogoRepository lo implementa el repositorio que conoce los
// catálogos y parámetros de la plataforma.
type LimitesCatalogoRepository interface {
	Limites(ctx context.Context) (domain.LimitesCatalogo, error)
}

type ConfigCatalogoRepository interface {
	GetByEmpresaID(ctx context.Context, empresaID string) (domain.ConfigCatalogo, error)
	Upsert(ctx context.Context, c domain.ConfigCatalogo) (domain.ConfigCatalogo, error)
}

type AjustarStockResult struct {
	ProductoID   string
	Cantidad     int64
	MovimientoID int64
}

type ProductoDetalle struct {
	Producto domain.Producto
	Stock    *int64
}

type ListarProductosFilter struct {
	Q      string
	Activo *bool
	Limit  int
	Offset int
}

type Service struct {
	empresas       EmpresaRepository
	usuarios       UsuarioRepository
	auditoria      *Auditoria
	series         SerieRepository
	clientes       ClienteRepository
	productos      ProductoRepository
	stock          StockInventarioRepository
	configCatalogo ConfigCatalogoRepository
}

func NewService(
	empresas EmpresaRepository,
	usuarios UsuarioRepository,
	series SerieRepository,
	clientes ClienteRepository,
	productos ProductoRepository,
	stock StockInventarioRepository,
	configCatalogo ConfigCatalogoRepository,
) *Service {
	return &Service{
		empresas: empresas, usuarios: usuarios, series: series,
		clientes: clientes, productos: productos, stock: stock,
		configCatalogo: configCatalogo,
	}
}

// ObtenerConfigCatalogo devuelve la configuración paramétrica de la empresa.
// Si no existe fila en BD retorna los valores default sin error.
func (s *Service) ObtenerConfigCatalogo(ctx context.Context, empresaID string) (domain.ConfigCatalogo, error) {
	if empresaID == "" {
		return domain.ConfigCatalogo{}, fmt.Errorf("%w: empresa requerida", domain.ErrInvalido)
	}
	return s.configCatalogo.GetByEmpresaID(ctx, empresaID)
}

type ActualizarConfigCatalogoInput struct {
	PrecioMinimo           *string
	PrecioMaximo           *string // cadena vacía = borrar el límite superior
	CargaMaxFilas          *int
	CargaMaxMB             *int
	UnidadesPermitidas     []string
	AfectacionesPermitidas []string
}

// ActualizarConfigCatalogo aplica los campos informados sobre la config actual y la persiste.
func (s *Service) ActualizarConfigCatalogo(ctx context.Context, empresaID string, input ActualizarConfigCatalogoInput) (domain.ConfigCatalogo, error) {
	if empresaID == "" {
		return domain.ConfigCatalogo{}, fmt.Errorf("%w: empresa requerida", domain.ErrInvalido)
	}
	cfg, err := s.configCatalogo.GetByEmpresaID(ctx, empresaID)
	if err != nil {
		return domain.ConfigCatalogo{}, err
	}
	cfg.EmpresaID = empresaID

	if input.PrecioMinimo != nil {
		d, err := decimal.NewFromString(*input.PrecioMinimo)
		if err != nil {
			return domain.ConfigCatalogo{}, fmt.Errorf("%w: precio_minimo invalido", domain.ErrInvalido)
		}
		cfg.PrecioMinimo = d
	}
	if input.PrecioMaximo != nil {
		if *input.PrecioMaximo == "" {
			cfg.PrecioMaximo = nil
		} else {
			d, err := decimal.NewFromString(*input.PrecioMaximo)
			if err != nil {
				return domain.ConfigCatalogo{}, fmt.Errorf("%w: precio_maximo invalido", domain.ErrInvalido)
			}
			cfg.PrecioMaximo = &d
		}
	}
	if input.CargaMaxFilas != nil {
		cfg.CargaMaxFilas = *input.CargaMaxFilas
	}
	if input.CargaMaxMB != nil {
		cfg.CargaMaxMB = *input.CargaMaxMB
	}
	if input.UnidadesPermitidas != nil {
		cfg.UnidadesPermitidas = input.UnidadesPermitidas
	}
	if input.AfectacionesPermitidas != nil {
		cfg.AfectacionesPermitidas = input.AfectacionesPermitidas
	}

	lim := domain.DefaultLimites()
	if fuente, ok := s.configCatalogo.(LimitesCatalogoRepository); ok {
		l, err := fuente.Limites(ctx)
		if err != nil {
			return domain.ConfigCatalogo{}, err
		}
		lim = l
	}
	if err := domain.ValidarConfigCatalogoCon(cfg, lim); err != nil {
		return domain.ConfigCatalogo{}, err
	}
	return s.configCatalogo.Upsert(ctx, cfg)
}

type CrearEmpresaInput struct {
	RUC             string
	RazonSocial     string
	DomicilioFiscal string
	Regimen         string
}

func (s *Service) CrearEmpresa(ctx context.Context, input CrearEmpresaInput) (domain.Empresa, error) {
	empresa := domain.Empresa{
		ID:              uuid.NewString(),
		RUC:             strings.TrimSpace(input.RUC),
		RazonSocial:     strings.TrimSpace(input.RazonSocial),
		DomicilioFiscal: strings.TrimSpace(input.DomicilioFiscal),
		Regimen:         strings.TrimSpace(input.Regimen),
		Activa:          true,
	}
	if err := domain.ValidarEmpresa(empresa); err != nil {
		return domain.Empresa{}, err
	}
	return s.empresas.Crear(ctx, empresa)
}

func (s *Service) ObtenerEmpresa(ctx context.Context, empresaID string) (domain.Empresa, error) {
	if empresaID == "" {
		return domain.Empresa{}, fmt.Errorf("%w: empresa requerida", domain.ErrInvalido)
	}
	return s.empresas.Obtener(ctx, empresaID)
}

// RUCEditable indica si el RUC todavía se puede corregir (sin comprobantes).
func (s *Service) RUCEditable(ctx context.Context, empresaID string) (bool, error) {
	tiene, err := s.empresas.TieneComprobantes(ctx, empresaID)
	return !tiene, err
}

type ActualizarEmpresaInput struct {
	ActorID         string
	RUC             *string
	RazonSocial     *string
	DomicilioFiscal *string
	Regimen         *string
	Activa          *bool
}

func (s *Service) ActualizarEmpresaMe(ctx context.Context, empresaID string, input ActualizarEmpresaInput) (domain.Empresa, error) {
	actual, err := s.ObtenerEmpresa(ctx, empresaID)
	if err != nil {
		return domain.Empresa{}, err
	}
	empresa := actual
	if input.RUC != nil {
		empresa.RUC = strings.TrimSpace(*input.RUC)
	}
	if input.RazonSocial != nil {
		empresa.RazonSocial = strings.TrimSpace(*input.RazonSocial)
	}
	if input.DomicilioFiscal != nil {
		empresa.DomicilioFiscal = strings.TrimSpace(*input.DomicilioFiscal)
	}
	if input.Regimen != nil {
		empresa.Regimen = strings.TrimSpace(*input.Regimen)
	}
	if input.Activa != nil {
		empresa.Activa = *input.Activa
	}
	tieneComprobantes := false
	if empresa.RUC != actual.RUC {
		if tieneComprobantes, err = s.empresas.TieneComprobantes(ctx, empresaID); err != nil {
			return domain.Empresa{}, err
		}
	}
	if err := domain.ValidarCambioEmpresa(actual, empresa, tieneComprobantes); err != nil {
		return domain.Empresa{}, err
	}
	actualizada, err := s.empresas.Actualizar(ctx, empresa)
	if err != nil {
		return domain.Empresa{}, err
	}
	if cambios := domain.CambiosEmpresa(actual, actualizada); len(cambios) > 0 {
		s.auditoria.Registrar(ctx, domain.Evento{
			EmpresaID: empresaID, ActorID: input.ActorID, Accion: domain.AccionEmpresaActualizada,
			RecursoTipo: domain.RecursoEmpresa, RecursoID: empresaID,
			Detalle: map[string]any{"cambios": cambios},
		})
	}
	return actualizada, nil
}

// La gestión de usuarios se extrajo a usuarios.go (Extract Class, semana 12).
// Estos métodos se conservan para no romper a quienes ya los usan (seed,
// harness de pruebas) y delegan en el servicio nuevo.

func (s *Service) CrearUsuario(ctx context.Context, empresaID string, input CrearUsuarioInput) (domain.Usuario, error) {
	return s.Usuarios().Crear(ctx, empresaID, input)
}

func (s *Service) ListarUsuarios(ctx context.Context, empresaID string) ([]domain.Usuario, error) {
	return s.Usuarios().Listar(ctx, empresaID)
}

func (s *Service) ActualizarUsuario(ctx context.Context, empresaID, usuarioID string, input ActualizarUsuarioInput) (domain.Usuario, error) {
	return s.Usuarios().Actualizar(ctx, empresaID, usuarioID, input)
}

// Usuarios devuelve el servicio de usuarios que comparte el repositorio.
func (s *Service) Usuarios() *Usuarios {
	return NewUsuarios(s.usuarios).ConAuditoria(s.auditoria)
}

// ConAuditoria activa la bitácora (la API la usa; seed y worker no).
func (s *Service) ConAuditoria(repo AuditoriaRepository) *Service {
	s.auditoria = NewAuditoria(repo)
	return s
}

// Auditoria da acceso a la bitácora (nil si no está activa: no registra nada).
func (s *Service) Auditoria() *Auditoria { return s.auditoria }

type CrearSerieInput struct {
	Tipo      domain.TipoSerie
	Serie     string
	Siguiente int64
}

func (s *Service) CrearSerie(ctx context.Context, empresaID string, input CrearSerieInput) (domain.Serie, error) {
	serie := domain.Serie{
		EmpresaID: empresaID,
		Tipo:      input.Tipo,
		Serie:     strings.ToUpper(strings.TrimSpace(input.Serie)),
		Siguiente: input.Siguiente,
		Activa:    true,
	}
	if serie.EmpresaID == "" {
		return domain.Serie{}, fmt.Errorf("%w: empresa requerida", domain.ErrInvalido)
	}
	if serie.Siguiente == 0 {
		serie.Siguiente = 1
	}
	if serie.Siguiente < 1 {
		return domain.Serie{}, fmt.Errorf("%w: siguiente debe ser positivo", domain.ErrInvalido)
	}
	if err := domain.ValidarSerie(serie.Tipo, serie.Serie); err != nil {
		return domain.Serie{}, err
	}
	return s.series.Crear(ctx, serie)
}

func (s *Service) ListarSeries(ctx context.Context, empresaID string) ([]domain.Serie, error) {
	if empresaID == "" {
		return nil, fmt.Errorf("%w: empresa requerida", domain.ErrInvalido)
	}
	return s.series.Listar(ctx, empresaID)
}

type ActualizarSerieInput struct {
	Siguiente *int64
	Activa    *bool
}

func (s *Service) ActualizarSerie(ctx context.Context, empresaID string, tipo domain.TipoSerie, codigo string, input ActualizarSerieInput) (domain.Serie, error) {
	codigo = strings.ToUpper(strings.TrimSpace(codigo))
	if err := domain.ValidarSerie(tipo, codigo); err != nil {
		return domain.Serie{}, err
	}
	serie, err := s.series.Obtener(ctx, empresaID, tipo, codigo)
	if err != nil {
		return domain.Serie{}, err
	}
	if input.Siguiente != nil {
		if *input.Siguiente < 1 {
			return domain.Serie{}, fmt.Errorf("%w: siguiente debe ser positivo", domain.ErrInvalido)
		}
		serie.Siguiente = *input.Siguiente
	}
	if input.Activa != nil {
		serie.Activa = *input.Activa
	}
	return s.series.Actualizar(ctx, serie)
}

type CrearClienteInput struct {
	TipoDoc     string
	Numero      string
	RazonSocial string
	Direccion   string
	Correo      string
}

func (s *Service) CrearCliente(ctx context.Context, empresaID string, input CrearClienteInput) (domain.Cliente, error) {
	if empresaID == "" {
		return domain.Cliente{}, fmt.Errorf("%w: empresa requerida", domain.ErrInvalido)
	}
	cliente := domain.Cliente{
		ID:          uuid.NewString(),
		EmpresaID:   empresaID,
		TipoDoc:     strings.TrimSpace(input.TipoDoc),
		Numero:      strings.TrimSpace(input.Numero),
		RazonSocial: strings.TrimSpace(input.RazonSocial),
		Direccion:   strings.TrimSpace(input.Direccion),
		Correo:      strings.TrimSpace(input.Correo),
		Activo:      true,
	}
	if err := domain.ValidarCliente(cliente); err != nil {
		return domain.Cliente{}, err
	}
	return s.clientes.Crear(ctx, cliente)
}

func (s *Service) ObtenerCliente(ctx context.Context, empresaID, clienteID string) (domain.Cliente, error) {
	if empresaID == "" || clienteID == "" {
		return domain.Cliente{}, fmt.Errorf("%w: empresa y cliente requeridos", domain.ErrInvalido)
	}
	return s.clientes.Obtener(ctx, empresaID, clienteID)
}

func (s *Service) ListarClientes(ctx context.Context, empresaID string, f ListarClientesFilter) ([]domain.Cliente, int, error) {
	if empresaID == "" {
		return nil, 0, fmt.Errorf("%w: empresa requerida", domain.ErrInvalido)
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	} else if limit > 100 {
		limit = 100
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	f.Limit = limit
	f.Offset = offset
	f.Q = strings.TrimSpace(f.Q)
	return s.clientes.Listar(ctx, empresaID, f)
}

type ActualizarClienteInput struct {
	RazonSocial *string
	Direccion   *string
	Correo      *string
	Activo      *bool
}

func (s *Service) ActualizarCliente(ctx context.Context, empresaID, clienteID string, input ActualizarClienteInput) (domain.Cliente, error) {
	cliente, err := s.ObtenerCliente(ctx, empresaID, clienteID)
	if err != nil {
		return domain.Cliente{}, err
	}
	if input.RazonSocial != nil {
		cliente.RazonSocial = strings.TrimSpace(*input.RazonSocial)
	}
	if input.Direccion != nil {
		cliente.Direccion = strings.TrimSpace(*input.Direccion)
	}
	if input.Correo != nil {
		cliente.Correo = strings.TrimSpace(*input.Correo)
	}
	if input.Activo != nil {
		cliente.Activo = *input.Activo
	}
	if err := domain.ValidarCliente(cliente); err != nil {
		return domain.Cliente{}, err
	}
	return s.clientes.Actualizar(ctx, cliente)
}

type CrearProductoInput struct {
	Codigo        string
	Descripcion   string
	Unidad        string
	Precio        decimal.Decimal
	Afectacion    string
	ControlaStock bool
	StockInicial  *int64
}

func (s *Service) CrearProducto(ctx context.Context, empresaID string, input CrearProductoInput) (ProductoDetalle, error) {
	if empresaID == "" {
		return ProductoDetalle{}, fmt.Errorf("%w: empresa requerida", domain.ErrInvalido)
	}
	unidad := strings.TrimSpace(input.Unidad)
	if unidad == "" {
		unidad = domain.UnidadNIU
	}
	producto := domain.Producto{
		ID:            uuid.NewString(),
		EmpresaID:     empresaID,
		Codigo:        strings.TrimSpace(input.Codigo),
		Descripcion:   strings.TrimSpace(input.Descripcion),
		Unidad:        unidad,
		Precio:        input.Precio,
		Afectacion:    strings.TrimSpace(input.Afectacion),
		ControlaStock: input.ControlaStock,
		Activo:        true,
	}
	if producto.ControlaStock && input.StockInicial == nil {
		return ProductoDetalle{}, fmt.Errorf("%w: stock_inicial requerido", domain.ErrInvalido)
	}
	if err := domain.ValidarProducto(producto, input.StockInicial); err != nil {
		return ProductoDetalle{}, err
	}
	if err := s.validarProductoContraConfig(ctx, empresaID, producto); err != nil {
		return ProductoDetalle{}, err
	}
	if _, err := s.productos.Crear(ctx, producto, input.StockInicial); err != nil {
		return ProductoDetalle{}, err
	}
	return s.productos.Obtener(ctx, empresaID, producto.ID)
}

func (s *Service) ObtenerProducto(ctx context.Context, empresaID, productoID string) (ProductoDetalle, error) {
	if empresaID == "" || productoID == "" {
		return ProductoDetalle{}, fmt.Errorf("%w: empresa y producto requeridos", domain.ErrInvalido)
	}
	return s.productos.Obtener(ctx, empresaID, productoID)
}

func (s *Service) ListarProductos(ctx context.Context, empresaID string, f ListarProductosFilter) ([]ProductoDetalle, int, error) {
	if empresaID == "" {
		return nil, 0, fmt.Errorf("%w: empresa requerida", domain.ErrInvalido)
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	} else if limit > 100 {
		limit = 100
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	f.Limit = limit
	f.Offset = offset
	f.Q = strings.TrimSpace(f.Q)
	return s.productos.Listar(ctx, empresaID, f)
}

type ActualizarProductoInput struct {
	Descripcion *string
	Unidad      *string
	Precio      *decimal.Decimal
	Afectacion  *string
	Activo      *bool
}

func (s *Service) ActualizarProducto(
	ctx context.Context,
	empresaID, productoID string,
	input ActualizarProductoInput,
) (ProductoDetalle, error) {
	detalle, err := s.ObtenerProducto(ctx, empresaID, productoID)
	if err != nil {
		return ProductoDetalle{}, err
	}
	producto := detalle.Producto
	if input.Descripcion != nil {
		producto.Descripcion = strings.TrimSpace(*input.Descripcion)
	}
	if input.Unidad != nil {
		unidad := strings.TrimSpace(*input.Unidad)
		if unidad == "" {
			unidad = domain.UnidadNIU
		}
		producto.Unidad = unidad
	}
	if input.Precio != nil {
		producto.Precio = *input.Precio
	}
	if input.Afectacion != nil {
		producto.Afectacion = strings.TrimSpace(*input.Afectacion)
	}
	if input.Activo != nil {
		producto.Activo = *input.Activo
	}
	if err := domain.ValidarProducto(producto, nil); err != nil {
		return ProductoDetalle{}, err
	}
	if err := s.validarProductoContraConfig(ctx, empresaID, producto); err != nil {
		return ProductoDetalle{}, err
	}
	if _, err := s.productos.Actualizar(ctx, producto); err != nil {
		return ProductoDetalle{}, err
	}
	return s.productos.Obtener(ctx, empresaID, productoID)
}

func (s *Service) DependenciasProducto(ctx context.Context, empresaID, productoID string) ([]DependenciaComprobante, error) {
	if empresaID == "" || productoID == "" {
		return nil, fmt.Errorf("%w: empresa y producto requeridos", domain.ErrInvalido)
	}
	return s.productos.DependenciasComprobantes(ctx, empresaID, productoID)
}

func (s *Service) EliminarProducto(ctx context.Context, empresaID, productoID string) error {
	if empresaID == "" || productoID == "" {
		return fmt.Errorf("%w: empresa y producto requeridos", domain.ErrInvalido)
	}
	if _, err := s.productos.Obtener(ctx, empresaID, productoID); err != nil {
		return err
	}
	return s.productos.Eliminar(ctx, empresaID, productoID)
}

func (s *Service) validarProductoContraConfig(ctx context.Context, empresaID string, producto domain.Producto) error {
	cfg, err := s.configCatalogo.GetByEmpresaID(ctx, empresaID)
	if err != nil {
		return err
	}
	return cfg.ValidarContraCatalogo(producto)
}

type AjustarStockInput struct {
	Tipo     string
	Cantidad int64
	Motivo   string
}

func (s *Service) AjustarStock(
	ctx context.Context,
	empresaID, productoID, usuarioID string,
	input AjustarStockInput,
) (AjustarStockResult, error) {
	if empresaID == "" || productoID == "" {
		return AjustarStockResult{}, fmt.Errorf("%w: empresa y producto requeridos", domain.ErrInvalido)
	}
	if err := domain.ValidarAjusteStock(input.Tipo, input.Cantidad, input.Motivo); err != nil {
		return AjustarStockResult{}, err
	}
	detalle, err := s.ObtenerProducto(ctx, empresaID, productoID)
	if err != nil {
		return AjustarStockResult{}, err
	}
	if !detalle.Producto.ControlaStock {
		return AjustarStockResult{}, fmt.Errorf("%w: producto no controla stock", domain.ErrInvalido)
	}
	motivo := strings.TrimSpace(input.Motivo)
	return s.stock.AjustarStock(ctx, empresaID, productoID, usuarioID, input.Tipo, input.Cantidad, motivo)
}

func (s *Service) ListarMovimientos(
	ctx context.Context,
	empresaID, productoID string,
	limit, offset int,
) ([]domain.StockMovimiento, int, error) {
	if empresaID == "" || productoID == "" {
		return nil, 0, fmt.Errorf("%w: empresa y producto requeridos", domain.ErrInvalido)
	}
	if _, err := s.ObtenerProducto(ctx, empresaID, productoID); err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 50
	} else if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return s.stock.ListarMovimientos(ctx, empresaID, productoID, limit, offset)
}
