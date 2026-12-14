package domain

import (
	"testing"

	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal   { return decimal.RequireFromString(s) }
func pd(s string) *decimal.Decimal { x := d(s); return &x }

func TestEstimar_RER(t *testing.T) {
	r := Regimen{Codigo: "especial", DeclaraIGV: true, TasaRenta: pd("0.015")}
	v := VentasPeriodo{Gravadas: d("1000"), IGV: d("180"), Total: d("1180")}
	e := Estimar(r, v, pd("50"), d("1000"), d("5500"))
	if !e.IGVResultado.Equal(d("130")) || !e.Renta.Equal(d("15")) || !e.TotalEstimado.Equal(d("145")) {
		t.Fatalf("estimacion RER = igv %s renta %s total %s", e.IGVResultado, e.Renta, e.TotalEstimado)
	}
}

func TestEstimar_MYPEExcedeTope(t *testing.T) {
	r := Regimen{Codigo: "mype", DeclaraIGV: true, TasaRenta: pd("0.01"), TasaRentaExceso: pd("0.015"), TopeUITAnual: pd("300")}
	v := VentasPeriodo{Gravadas: d("10000"), IGV: d("1800"), Total: d("11800")}
	if e := Estimar(r, v, nil, d("2000000"), d("5500")); !e.RentaTasa.Equal(d("0.015")) {
		t.Fatalf("tasa = %s, quiere 0.015", e.RentaTasa)
	}
	if e := Estimar(r, v, nil, d("10000"), d("5500")); !e.RentaTasa.Equal(d("0.01")) || !e.Renta.Equal(d("100")) {
		t.Fatalf("tasa = %s renta %s", e.RentaTasa, e.Renta)
	}
}

func TestEstimar_RUS(t *testing.T) {
	r := Regimen{Codigo: "rus", Cuota1: pd("20"), Tope1: pd("5000"), Cuota2: pd("50"), Tope2: pd("8000")}
	if e := Estimar(r, VentasPeriodo{Total: d("6000")}, nil, d("0"), d("5500")); e.CategoriaRUS != 2 || !e.TotalEstimado.Equal(d("50")) {
		t.Fatalf("rus = cat %d total %s", e.CategoriaRUS, e.TotalEstimado)
	}
	if e := Estimar(r, VentasPeriodo{Total: d("9000")}, nil, d("0"), d("5500")); e.CuotaRUS != nil {
		t.Fatal("sobre el tope no debe haber cuota")
	}
}

func TestEstimar_SaldoAFavor(t *testing.T) {
	r := Regimen{Codigo: "general", DeclaraIGV: true, TasaRenta: pd("0.015")}
	v := VentasPeriodo{Gravadas: d("100"), IGV: d("18"), Total: d("118")}
	e := Estimar(r, v, pd("40"), d("100"), d("5500"))
	if !e.IGVResultado.Equal(d("-22")) || !e.TotalEstimado.Equal(d("2")) {
		t.Fatalf("igv %s total %s", e.IGVResultado, e.TotalEstimado)
	}
}
