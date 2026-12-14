package domain

import (
	"github.com/shopspring/decimal"
)

// Regimen tributario de una empresa (catálogo administrado por el superadmin).
type Regimen struct {
	Codigo          string
	Nombre          string
	Descripcion     string
	PermiteFactura  bool
	DeclaraIGV      bool
	TasaRenta       *decimal.Decimal
	TasaRentaExceso *decimal.Decimal
	TopeUITAnual    *decimal.Decimal
	Cuota1, Tope1   *decimal.Decimal
	Cuota2, Tope2   *decimal.Decimal
	Habilitado      bool
	Orden           int
}

// VentasPeriodo son las ventas de un mes, ya netas de notas de crédito y sin
// comprobantes anulados ni rechazados.
type VentasPeriodo struct {
	Gravadas   decimal.Decimal // base imponible
	Exoneradas decimal.Decimal
	Inafectas  decimal.Decimal
	IGV        decimal.Decimal
	Total      decimal.Decimal
}

// IngresosNetos: valor de venta sin IGV (base de los pagos a cuenta de renta).
func (v VentasPeriodo) IngresosNetos() decimal.Decimal {
	return v.Gravadas.Add(v.Exoneradas).Add(v.Inafectas)
}

// Estimacion es un cálculo de apoyo para el contador: no es la declaración.
type Estimacion struct {
	IngresosNetos decimal.Decimal
	// IGV: IGV de ventas, crédito fiscal (IGV de compras informado) y resultado.
	DeclaraIGV    bool
	IGVVentas     decimal.Decimal
	IGVCompras    *decimal.Decimal
	IGVResultado  decimal.Decimal // > 0 a pagar; < 0 saldo a favor
	RentaTasa     *decimal.Decimal
	Renta         decimal.Decimal
	CuotaRUS      *decimal.Decimal
	CategoriaRUS  int
	TotalEstimado decimal.Decimal
	Notas         []string
}

var cien = decimal.NewFromInt(100)

// Estimar calcula el IGV y el pago a cuenta de renta de un mes según el
// régimen. ingresosAnio son los ingresos netos del año hasta este mes
// (inclusive), para el tope del MYPE Tributario. Pensado para una empresa sin
// casos especiales (saldo a favor anterior, detracciones, retenciones).
func Estimar(r Regimen, v VentasPeriodo, igvCompras *decimal.Decimal, ingresosAnio, uit decimal.Decimal) Estimacion {
	e := Estimacion{IngresosNetos: v.IngresosNetos().Round(2), DeclaraIGV: r.DeclaraIGV}
	if r.Codigo == "rus" {
		ingresos := v.Total
		switch {
		case r.Tope1 != nil && r.Cuota1 != nil && ingresos.LessThanOrEqual(*r.Tope1):
			e.CategoriaRUS, e.CuotaRUS = 1, r.Cuota1
		case r.Tope2 != nil && r.Cuota2 != nil && ingresos.LessThanOrEqual(*r.Tope2):
			e.CategoriaRUS, e.CuotaRUS = 2, r.Cuota2
		default:
			e.Notas = append(e.Notas, "Los ingresos del mes superan el tope del Nuevo RUS: la empresa debe cambiar de régimen.")
		}
		if e.CuotaRUS != nil {
			e.TotalEstimado = *e.CuotaRUS
		}
		e.Notas = append(e.Notas, "En el Nuevo RUS la cuota fija reemplaza al IGV y a la renta.")
		return e
	}

	if r.DeclaraIGV {
		e.IGVVentas = v.IGV.Round(2)
		e.IGVResultado = e.IGVVentas
		if igvCompras != nil {
			c := igvCompras.Round(2)
			e.IGVCompras = &c
			e.IGVResultado = e.IGVVentas.Sub(c)
		} else {
			e.Notas = append(e.Notas, "Sin IGV de compras: el IGV a pagar no descuenta crédito fiscal.")
		}
	}

	if r.TasaRenta != nil {
		tasa := *r.TasaRenta
		if r.TopeUITAnual != nil && r.TasaRentaExceso != nil && uit.IsPositive() {
			tope := r.TopeUITAnual.Mul(uit)
			if ingresosAnio.GreaterThan(tope) {
				tasa = *r.TasaRentaExceso
				e.Notas = append(e.Notas, "Los ingresos del año superan "+r.TopeUITAnual.String()+" UIT: se aplica la tasa mayor (o el coeficiente, si corresponde).")
			}
		}
		e.RentaTasa = &tasa
		e.Renta = e.IngresosNetos.Mul(tasa).Round(0)
		if r.Codigo == "general" {
			e.Notas = append(e.Notas, "Régimen General: si hubo impuesto el año anterior se usa el coeficiente; el contador lo confirma.")
		}
	}

	e.TotalEstimado = e.Renta
	if e.IGVResultado.IsPositive() {
		e.TotalEstimado = e.TotalEstimado.Add(e.IGVResultado.Round(0))
	} else if e.IGVResultado.IsNegative() {
		e.Notas = append(e.Notas, "El IGV de compras supera al de ventas: queda saldo a favor para el mes siguiente.")
	}
	return e
}

// PorcentajeTexto formatea una tasa (0.015) como "1.5".
func PorcentajeTexto(t decimal.Decimal) string {
	return t.Mul(cien).String()
}
