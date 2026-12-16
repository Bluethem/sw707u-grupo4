package domain

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// Unidades de medida SUNAT habilitadas por defecto (si no hay catálogo en BD).
var UnidadesSUNAT = []string{"NIU", "ZZ", "KGM", "LTR", "MTR", "BX"}

// LimitesCatalogo son los valores que fija la plataforma (superadmin): códigos
// habilitados en los catálogos SUNAT y topes de la carga masiva.
type LimitesCatalogo struct {
	Unidades     []string
	Afectaciones []string
	MaxFilas     int
	MaxMB        int
}

// DefaultLimites aplica cuando no hay catálogos en la base de datos.
func DefaultLimites() LimitesCatalogo {
	return LimitesCatalogo{
		Unidades:     append([]string{}, UnidadesSUNAT...),
		Afectaciones: []string{AfectacionGravado, AfectacionExonerado, AfectacionInafecto},
		MaxFilas:     2000,
		MaxMB:        20,
	}
}

// ConfigCatalogo contiene las reglas de validación del catálogo para una empresa.
// Si la empresa no tiene fila en BD se usan los valores de DefaultConfigCatalogo().
type ConfigCatalogo struct {
	EmpresaID              string
	PrecioMinimo           decimal.Decimal
	PrecioMaximo           *decimal.Decimal // nil = sin límite superior
	CargaMaxFilas          int
	CargaMaxMB             int
	UnidadesPermitidas     []string
	AfectacionesPermitidas []string
	ActualizadoEn          time.Time
}

// DefaultConfigCatalogo devuelve la configuración base que aplica cuando
// una empresa no tiene fila explícita en config_catalogo.
func DefaultConfigCatalogo(empresaID string) ConfigCatalogo {
	return ConfigCatalogo{
		EmpresaID:              empresaID,
		PrecioMinimo:           decimal.NewFromFloat(0.01),
		PrecioMaximo:           nil,
		CargaMaxFilas:          500,
		CargaMaxMB:             2,
		UnidadesPermitidas:     append([]string{}, UnidadesSUNAT...),
		AfectacionesPermitidas: []string{AfectacionGravado, AfectacionExonerado, AfectacionInafecto},
	}
}

// ValidarConfigCatalogo verifica la configuración con los límites por defecto.
func ValidarConfigCatalogo(c ConfigCatalogo) error {
	return ValidarConfigCatalogoCon(c, DefaultLimites())
}

// ValidarConfigCatalogoCon verifica que los valores propuestos sean coherentes
// y estén dentro de lo que habilita la plataforma.
func ValidarConfigCatalogoCon(c ConfigCatalogo, lim LimitesCatalogo) error {
	if !c.PrecioMinimo.GreaterThan(decimal.Zero) {
		return fmt.Errorf("%w: precio_minimo debe ser > 0", ErrInvalido)
	}
	if c.PrecioMaximo != nil && c.PrecioMaximo.LessThan(c.PrecioMinimo) {
		return fmt.Errorf("%w: precio_maximo debe ser >= precio_minimo", ErrInvalido)
	}
	if c.CargaMaxFilas < 1 || c.CargaMaxFilas > lim.MaxFilas {
		return fmt.Errorf("%w: carga_max_filas debe estar entre 1 y %d", ErrInvalido, lim.MaxFilas)
	}
	if c.CargaMaxMB < 1 || c.CargaMaxMB > lim.MaxMB {
		return fmt.Errorf("%w: carga_max_mb debe estar entre 1 y %d", ErrInvalido, lim.MaxMB)
	}
	if len(c.UnidadesPermitidas) == 0 {
		return fmt.Errorf("%w: debe haber al menos una unidad permitida", ErrInvalido)
	}
	for _, u := range c.UnidadesPermitidas {
		if !contiene(lim.Unidades, u) {
			return fmt.Errorf("%w: unidad %q no habilitada en la plataforma", ErrInvalido, u)
		}
	}
	if len(c.AfectacionesPermitidas) == 0 {
		return fmt.Errorf("%w: debe haber al menos una afectacion permitida", ErrInvalido)
	}
	for _, a := range c.AfectacionesPermitidas {
		if !contiene(lim.Afectaciones, a) {
			return fmt.Errorf("%w: afectacion %q no habilitada en la plataforma", ErrInvalido, a)
		}
	}
	return nil
}

func contiene(lista []string, v string) bool {
	for _, x := range lista {
		if x == v {
			return true
		}
	}
	return false
}

// UnidadPermitida verifica si una unidad está en la lista configurada.
func (c ConfigCatalogo) UnidadPermitida(u string) bool {
	for _, v := range c.UnidadesPermitidas {
		if v == u {
			return true
		}
	}
	return false
}

// AfectacionPermitida verifica si una afectación está en la lista configurada.
func (c ConfigCatalogo) AfectacionPermitida(a string) bool {
	for _, v := range c.AfectacionesPermitidas {
		if v == a {
			return true
		}
	}
	return false
}

// PrecioEnRango verifica si un precio cumple los límites configurados.
func (c ConfigCatalogo) PrecioEnRango(precio decimal.Decimal) error {
	if precio.LessThan(c.PrecioMinimo) {
		return fmt.Errorf("%w: precio %s es menor al mínimo permitido %s",
			ErrInvalido, precio.StringFixed(2), c.PrecioMinimo.StringFixed(2))
	}
	if c.PrecioMaximo != nil && precio.GreaterThan(*c.PrecioMaximo) {
		return fmt.Errorf("%w: precio %s supera el máximo permitido %s",
			ErrInvalido, precio.StringFixed(2), c.PrecioMaximo.StringFixed(2))
	}
	return nil
}

// ValidarContraCatalogo aplica las reglas paramétricas de la empresa al producto.
func (c ConfigCatalogo) ValidarContraCatalogo(p Producto) error {
	if p.Unidad != "" && !c.UnidadPermitida(p.Unidad) {
		return fmt.Errorf("%w: unidad %q no permitida", ErrInvalido, p.Unidad)
	}
	if p.Afectacion != "" && !c.AfectacionPermitida(p.Afectacion) {
		return fmt.Errorf("%w: afectacion %q no permitida", ErrInvalido, p.Afectacion)
	}
	if !p.Precio.IsZero() {
		return c.PrecioEnRango(p.Precio)
	}
	return nil
}
