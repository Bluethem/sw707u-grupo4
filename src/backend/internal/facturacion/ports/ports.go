package ports

import (
	"context"
	"errors"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/shopspring/decimal"
)

type Tx interface{} // opaque; adapters define concrete

type UnitOfWork interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
}

// ProductoEmision son los datos del producto que la emisión necesita: estado,
// control de stock y los datos que se copian en la línea del comprobante.
type ProductoEmision struct {
	Codigo        string
	Descripcion   string
	Unidad        string
	Precio        decimal.Decimal
	Afectacion    domain.Afectacion
	ControlaStock bool
	Activo        bool
}

type StockLinea struct {
	ProductoID string
	Cantidad   int64
}

type StockPort interface {
	Descontar(ctx context.Context, tx Tx, empresaID string, lineas []StockLinea) error
}

type SeriesRepository interface {
	SiguienteNumero(ctx context.Context, tx Tx, empresaID string, tipo domain.TipoComprobante, serie string) (int64, error)
}

type ComprobanteRepository interface {
	GetByIdempotencyKey(ctx context.Context, tx Tx, empresaID, key string) (*domain.Comprobante, error)
	Insert(ctx context.Context, tx Tx, c *domain.Comprobante) error
}

type ListFilter struct {
	FechaDesde *time.Time
	FechaHasta *time.Time
	Tipo       string
	Estado     string
	Serie      string
	Numero     *int64
	Q          string
	Limit      int
	Offset     int
}

type ComprobanteQuery interface {
	// GetByID retorna (nil, nil) cuando el comprobante no existe para la empresa.
	GetByID(ctx context.Context, empresaID, id string) (*domain.Comprobante, error)
	// List retorna cabeceras sin lineas. FechaDesde y FechaHasta son dias inclusivos.
	List(ctx context.Context, empresaID string, f ListFilter) (items []domain.Comprobante, total int, err error)
}

type ConsultaPublicaCriteria struct {
	RUC               string
	TipoDoc           string
	ClienteNumero     string
	Serie             string
	NumeroComprobante int64
	Fecha             time.Time
	Monto             decimal.Decimal
}

type ConsultaPublicaMatch struct {
	ID          string
	EmpresaID   string
	Tipo        domain.TipoComprobante
	Serie       string
	Numero      int64
	Estado      domain.EstadoComprobante
	EmisorRazon string
	Total       decimal.Decimal
	CreadoEn    time.Time
}

type ConsultaPublicaRepository interface {
	Match(ctx context.Context, c ConsultaPublicaCriteria) (*ConsultaPublicaMatch, error)
}

// ComprobanteEnvioStore lectura/actualizacion de estado para el worker de envio.
type ComprobanteEnvioStore interface {
	GetByComprobanteID(ctx context.Context, id string) (*domain.Comprobante, error)
	UpdateEstado(ctx context.Context, id string, estado domain.EstadoComprobante) error
}

type ComprobanteLifecycle interface {
	MarcarPendienteBaja(ctx context.Context, tx Tx, empresaID, id, motivo string) error
	PonerEstadoPendiente(ctx context.Context, tx Tx, id string) error
}

type EnvioOutboxReader interface {
	LatestEnvioJob(ctx context.Context, comprobanteID string) (estado, ultimoError string, ok bool, err error)
}

const (
	TipoTrabajoEnvioComprobante = "envio_comprobante"
	TipoTrabajoBajaFactura      = "baja_factura"
	TipoTrabajoResumenDiario    = "resumen_diario"
)

type OutboxPublisher interface {
	EnqueueEnvio(ctx context.Context, tx Tx, comprobanteID string) error
	EnqueueBaja(ctx context.Context, tx Tx, comprobanteID string) error
	EnqueueResumen(ctx context.Context, tx Tx, resumenID string) error
	RequeueEnvio(ctx context.Context, tx Tx, comprobanteID string) error
}

const (
	WebhookComprobanteAceptado  = "comprobante.aceptado"
	WebhookComprobanteRechazado = "comprobante.rechazado"
	WebhookComprobanteObservado = "comprobante.observado"
	WebhookComprobanteAnulado   = "comprobante.anulado"
)

type WebhookPublisher interface {
	EncolarEstadoComprobante(ctx context.Context, empresaID, comprobanteID, evento string) error
}

type BoletaInformable struct {
	ID     string
	Estado domain.EstadoComprobante
}

type ResumenWorkerItem struct {
	ComprobanteID string
	Anulado       bool
}

type ResumenStore interface {
	List(ctx context.Context, empresaID string) ([]domain.ResumenDiario, error)
	GetByID(ctx context.Context, empresaID, id string) (*domain.ResumenDiario, error)
	BoletasInformables(ctx context.Context, tx Tx, empresaID string, fecha time.Time) ([]BoletaInformable, error)
	NextCorrelativo(ctx context.Context, tx Tx, empresaID string, fecha time.Time) (int, error)
	Insert(ctx context.Context, tx Tx, r *domain.ResumenDiario) error
	GetWorkerData(ctx context.Context, resumenID string) (estado domain.EstadoResumen, items []ResumenWorkerItem, err error)
	UpdateEstado(ctx context.Context, resumenID string, estado domain.EstadoResumen, ticket string) error
}

type OutboxJob struct {
	ID            int64
	ComprobanteID string
	ReferenciaID  string
	TipoTrabajo   string
	Estado        string
	Intentos      int
	DisponibleEn  time.Time
	CreadoEn      time.Time
	UltimoError   string
	ActualizadoEn time.Time
}

type OutboxConsumer interface {
	Claim(ctx context.Context, limit int) ([]OutboxJob, error)
	Complete(ctx context.Context, jobID int64) error
	CompleteWithError(ctx context.Context, jobID int64, errMsg string) error
	Retry(ctx context.Context, jobID int64, intentos int, disponibleEn time.Time, errMsg string) error
	Fail(ctx context.Context, jobID int64, errMsg string) error
}

type SunatResult struct {
	Aceptado bool
	Codigo   string
	Mensaje  string
	CDR      []byte
}

// ErrGatewayOcupado indica que el gateway no envió por un límite de ritmo
// local (no es una falla de SUNAT). El trabajo se reprograma sin gastar un
// intento. Si el error implementa Espera() time.Duration, se usa esa espera.
var ErrGatewayOcupado = errors.New("gateway ocupado: límite de ritmo")

type SunatGateway interface {
	Enviar(ctx context.Context, comprobanteID string, xml []byte) (SunatResult, error)
	EnviarBaja(ctx context.Context, comprobanteID, motivo string) (SunatResult, error)
	EnviarResumen(ctx context.Context, resumenID string, payload []byte) (SunatResult, error)
}

type FirmaPort interface {
	FirmarXML(ctx context.Context, xml []byte) ([]byte, error)
}

type PdfPort interface {
	Generar(ctx context.Context, c *domain.Comprobante) ([]byte, error)
}

type StoragePort interface {
	Guardar(ctx context.Context, key string, data []byte) error
	Leer(ctx context.Context, key string) ([]byte, error)
}

var ErrCredencialesNoConfiguradas = errors.New("credenciales SUNAT no configuradas")

// SunatCredenciales contiene las credenciales descifradas de una empresa.
type SunatCredenciales struct {
	EmpresaID     string
	RUC           string
	SOLUser       string
	SOLPassword   string
	CertPFX       []byte
	CertPassword  string
	Env           string
	MinInterval   time.Duration
	MaxEnviosDia  int
	Activo        bool
	ActualizadoEn time.Time
}

type SunatCredencialesRepository interface {
	Obtener(ctx context.Context, empresaID string) (*SunatCredenciales, error)
	Guardar(ctx context.Context, c SunatCredenciales) error
	Eliminar(ctx context.Context, empresaID string) error
}

type FirmaResolver interface {
	FirmaFor(ctx context.Context, empresaID string) (FirmaPort, error)
}

type SunatGatewayResolver interface {
	GatewayFor(ctx context.Context, empresaID string) (SunatGateway, error)
}

// SunatLimit es la política de ritmo aplicada antes de cada envío a SUNAT.
type SunatLimit struct {
	Namespace       string
	RUC             string
	MinInterval     time.Duration
	MaxEnviosDia    int
	GlobalMaxPerMin int
}

// RateLimiter devuelve cuánto esperar antes de permitir el envío (0 = permitido).
type RateLimiter interface {
	Tomar(ctx context.Context, limit SunatLimit) (time.Duration, error)
}
