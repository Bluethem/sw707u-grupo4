// Package padron lee el "padrón reducido del RUC" que SUNAT publica a diario
// en https://www2.sunat.gob.pe/padron_reducido_ruc.zip: un TXT separado por
// "|" en ISO-8859-1, con una fila por contribuyente.
package padron

import (
	"archive/zip"
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// URLOficial es la dirección pública del padrón reducido en SUNAT.
const URLOficial = "https://www2.sunat.gob.pe/padron_reducido_ruc.zip"

// Registro es una fila útil del padrón.
type Registro struct {
	RUC         string
	RazonSocial string
	Estado      string // ACTIVO, BAJA DE OFICIO, SUSPENSION TEMPORAL, …
	Condicion   string // HABIDO, NO HABIDO, NO HALLADO, …
	Ubigeo      string
	Direccion   string
}

// Columnas del TXT (cabecera de SUNAT):
// RUC|NOMBRE O RAZÓN SOCIAL|ESTADO DEL CONTRIBUYENTE|CONDICIÓN DE DOMICILIO|
// UBIGEO|TIPO DE VÍA|NOMBRE DE VÍA|CÓDIGO DE ZONA|TIPO DE ZONA|NÚMERO|
// INTERIOR|LOTE|DEPARTAMENTO|MANZANA|KILÓMETRO|
const minColumnas = 5

// ParsearLinea convierte una línea (ya en UTF-8) en Registro. ok=false para
// la cabecera, líneas vacías o filas sin un RUC de 11 dígitos.
func ParsearLinea(linea string) (Registro, bool) {
	campos := strings.Split(strings.TrimRight(linea, "\r\n"), "|")
	if len(campos) < minColumnas {
		return Registro{}, false
	}
	ruc := strings.TrimSpace(campos[0])
	if len(ruc) != 11 || !soloDigitos(ruc) {
		return Registro{}, false
	}
	r := Registro{
		RUC:         ruc,
		RazonSocial: limpiar(campos[1]),
		Estado:      limpiar(campos[2]),
		Condicion:   limpiar(campos[3]),
		Ubigeo:      limpiar(campos[4]),
	}
	// Dirección: tipo y nombre de vía, zona, número, interior, lote, dpto, mz, km.
	var partes []string
	for i, prefijo := range []string{"", "", "", "", "N° ", "INT. ", "LT. ", "DPTO. ", "MZ. ", "KM. "} {
		idx := 5 + i
		if idx >= len(campos) {
			break
		}
		v := limpiar(campos[idx])
		if v == "" {
			continue
		}
		if prefijo != "" && strings.HasPrefix(v, strings.TrimSpace(prefijo)) {
			prefijo = "" // el dato ya trae su prefijo ("INT. P-2")
		}
		partes = append(partes, prefijo+v)
	}
	r.Direccion = strings.Join(partes, " ")
	return r, true
}

// Leer recorre el padrón (ZIP de SUNAT o TXT ya extraído) y llama a fn por
// cada registro válido. Devuelve cuántos registros leyó.
func Leer(ruta string, fn func(Registro) error) (int, error) {
	if strings.HasSuffix(strings.ToLower(ruta), ".zip") {
		zr, err := zip.OpenReader(ruta)
		if err != nil {
			return 0, fmt.Errorf("padron: abrir zip: %w", err)
		}
		defer zr.Close()
		for _, f := range zr.File {
			if !strings.HasSuffix(strings.ToLower(f.Name), ".txt") {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return 0, fmt.Errorf("padron: abrir %s: %w", f.Name, err)
			}
			defer rc.Close()
			return LeerTexto(rc, fn)
		}
		return 0, fmt.Errorf("padron: el zip no contiene un .txt")
	}
	f, err := os.Open(ruta)
	if err != nil {
		return 0, fmt.Errorf("padron: abrir: %w", err)
	}
	defer f.Close()
	return LeerTexto(f, fn)
}

// LeerTexto procesa el TXT del padrón en ISO-8859-1.
func LeerTexto(r io.Reader, fn func(Registro) error) (int, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	n := 0
	for sc.Scan() {
		reg, ok := ParsearLinea(latin1(sc.Bytes()))
		if !ok {
			continue
		}
		if err := fn(reg); err != nil {
			return n, err
		}
		n++
	}
	if err := sc.Err(); err != nil {
		return n, fmt.Errorf("padron: leer: %w", err)
	}
	return n, nil
}

// latin1 convierte ISO-8859-1 a UTF-8 (cada byte es un code point).
func latin1(b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		sb.WriteRune(rune(c))
	}
	return sb.String()
}

func limpiar(s string) string {
	s = strings.TrimSpace(s)
	if s == "-" || s == "----" {
		return ""
	}
	return strings.Join(strings.Fields(s), " ")
}

func soloDigitos(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
