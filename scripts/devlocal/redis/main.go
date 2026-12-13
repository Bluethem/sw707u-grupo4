// devredis levanta un servidor compatible con Redis, en memoria, para
// desarrollo y pruebas locales sin Docker (usa github.com/alicebob/miniredis).
//
// No persiste datos: al detenerlo se pierden las sesiones (hay que volver a
// iniciar sesión). No usar en producción.
//
//	go run . -addr 127.0.0.1:6379
package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:6379", "dirección donde escuchar")
	flag.Parse()

	s := miniredis.NewMiniRedis()
	if err := s.StartAddr(*addr); err != nil {
		log.Fatalf("devredis: %v", err)
	}
	log.Printf("devredis escuchando en %s (en memoria, solo desarrollo)", s.Addr())

	// miniredis no hace correr los TTL por sí solo: sin esto las claves con
	// expiración (límites por minuto, sesiones) nunca vencen y el límite de
	// solicitudes queda bloqueado para siempre.
	go func() {
		const paso = 250 * time.Millisecond
		previo := time.Now()
		for range time.Tick(paso) {
			ahora := time.Now()
			s.SetTime(ahora)
			s.FastForward(ahora.Sub(previo))
			previo = ahora
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	s.Close()
	log.Print("devredis detenido")
}
