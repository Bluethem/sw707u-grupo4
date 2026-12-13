package padron_test

import (
	"bytes"
	"testing"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/padron"
)

// Fragmento con el formato real del TXT de SUNAT, en ISO-8859-1 ("Ó" = 0xD3).
var muestra = []byte("RUC|NOMBRE O RAZ\xd3N SOCIAL|ESTADO DEL CONTRIBUYENTE|CONDICI\xd3N DE DOMICILIO|UBIGEO|TIPO DE V\xcdA|NOMBRE DE V\xcdA|C\xd3DIGO DE ZONA|TIPO DE ZONA|N\xdaMERO|INTERIOR|LOTE|DEPARTAMENTO|MANZANA|KIL\xd3METRO|\r\n" +
	"20100070970|SUPERMERCADOS PERUANOS SOCIEDAD ANONIMA|ACTIVO|HABIDO|150140|CAL.|MORELLI|-|-|181|INT. P-2|-|-|-|-|\r\n" +
	"10456789123|P\xc9REZ  GARC\xcdA ANA|BAJA DE OFICIO|NO HABIDO|-|-|-|-|-|-|-|-|-|-|-|\r\n" +
	"123|FILA ROTA|ACTIVO|HABIDO|-|\r\n")

func TestLeerTexto(t *testing.T) {
	var regs []padron.Registro
	n, err := padron.LeerTexto(bytes.NewReader(muestra), func(r padron.Registro) error {
		regs = append(regs, r)
		return nil
	})
	if err != nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	a := regs[0]
	if a.RUC != "20100070970" || a.Estado != "ACTIVO" || a.Condicion != "HABIDO" || a.Ubigeo != "150140" {
		t.Fatalf("registro 1 = %+v", a)
	}
	if a.Direccion != "CAL. MORELLI N° 181 INT. P-2" {
		t.Fatalf("dirección = %q", a.Direccion)
	}
	b := regs[1]
	if b.RazonSocial != "PÉREZ GARCÍA ANA" || b.Condicion != "NO HABIDO" || b.Direccion != "" {
		t.Fatalf("registro 2 = %+v", b)
	}
}
