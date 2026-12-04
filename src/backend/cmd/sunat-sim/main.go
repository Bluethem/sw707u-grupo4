// Command sunat-sim levanta un simulador local del servicio billService de
// SUNAT para probar FlowFacture sin SUNAT (ver adapters/sunat/simulador).
//
//	sunat-sim                                  # escucha en :8090
//	sunat-sim -generar-certificado demo.pfx    # crea un .pfx de prueba y termina
//
// Variables de entorno (opcionales): SIM_ADDR, SIM_SOL_USER, SIM_SOL_PASSWORD,
// SIM_LATENCIA (p. ej. 300ms), SIM_TASA_FALLA (0 a 1).
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/sunat/simulador"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	addr := flag.String("addr", getenv("SIM_ADDR", ":8090"), "dirección de escucha")
	usuario := flag.String("usuario", os.Getenv("SIM_SOL_USER"), "usuario SOL esperado (vacío: cualquiera)")
	clave := flag.String("clave", os.Getenv("SIM_SOL_PASSWORD"), "clave SOL esperada (vacía: cualquiera no vacía)")
	latencia := flag.Duration("latencia", durEnv("SIM_LATENCIA", 0), "latencia agregada a cada respuesta")
	tasaFalla := flag.Float64("tasa-falla", floatEnv("SIM_TASA_FALLA", 0), "probabilidad (0-1) de responder HTTP 503")
	certPath := flag.String("generar-certificado", "", "crea un .pfx de prueba en esta ruta y termina")
	certPass := flag.String("password", "simulador", "password del .pfx generado")
	certCN := flag.String("cn", "FlowFacture pruebas", "nombre (CN) del certificado generado")
	sobrescribir := flag.Bool("sobrescribir", false, "reemplaza el .pfx si ya existe")
	flag.Parse()

	if *certPath != "" {
		return generarCertificado(*certPath, *certPass, *certCN, *sobrescribir)
	}
	if *tasaFalla < 0 || *tasaFalla > 1 {
		return fmt.Errorf("tasa-falla debe estar entre 0 y 1")
	}

	sim := simulador.Nuevo(simulador.Config{
		Usuario: *usuario, Clave: *clave, Latencia: *latencia, TasaFalla: *tasaFalla,
	})
	srv := &http.Server{Addr: *addr, Handler: sim, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("sunat-sim escuchando en %s (latencia=%s tasa_falla=%.2f usuario=%q)", *addr, *latencia, *tasaFalla, *usuario)
	log.Printf("sunat-sim: NO es SUNAT; los CDR que emite no tienen validez tributaria")
	return srv.ListenAndServe()
}

func generarCertificado(path, password, cn string, sobrescribir bool) error {
	if _, err := os.Stat(path); err == nil && !sobrescribir {
		log.Printf("sunat-sim: %s ya existe; se conserva (use -sobrescribir para reemplazarlo)", path)
		return nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	pfx, err := simulador.GenerarCertificadoPrueba(cn, password, 365*24*time.Hour)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, pfx, 0o600); err != nil {
		return err
	}
	log.Printf("sunat-sim: certificado de prueba creado en %s (válido 1 año)", path)
	return nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func durEnv(k string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(k)); err == nil {
		return d
	}
	return def
}

func floatEnv(k string, def float64) float64 {
	if f, err := strconv.ParseFloat(os.Getenv(k), 64); err == nil {
		return f
	}
	return def
}
