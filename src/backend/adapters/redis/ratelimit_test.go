package redis

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	redislib "github.com/redis/go-redis/v9"
)

func newLimiterTestClient(t *testing.T) *redislib.Client {
	t.Helper()
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		t.Skip("REDIS_URL no configurado; se omite el test de integración con Redis")
	}
	options, err := redislib.ParseURL(redisURL)
	if err != nil {
		t.Fatalf("parse REDIS_URL: %v", err)
	}
	client := redislib.NewClient(options)
	t.Cleanup(func() { _ = client.Close() })
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("Redis no disponible: %v", err)
	}
	return client
}

func uniqueRUC(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("test-%d", time.Now().UnixNano())
}

func TestRedisLimiter_Tomar_RespectsMinInterval(t *testing.T) {
	client := newLimiterTestClient(t)
	limiter := NewRedisLimiter(client)
	ctx := context.Background()
	ruc := uniqueRUC(t)

	limit := ports.SunatLimit{Namespace: ruc, RUC: ruc, MinInterval: 200 * time.Millisecond}
	wait, err := limiter.Tomar(ctx, limit)
	if err != nil {
		t.Fatalf("Tomar: %v", err)
	}
	if wait != 0 {
		t.Fatalf("first wait=%v want 0", wait)
	}

	wait, err = limiter.Tomar(ctx, limit)
	if err != nil {
		t.Fatalf("Tomar second: %v", err)
	}
	if wait <= 0 {
		t.Fatalf("second wait=%v want >0", wait)
	}

	time.Sleep(220 * time.Millisecond)
	wait, err = limiter.Tomar(ctx, limit)
	if err != nil {
		t.Fatalf("Tomar third: %v", err)
	}
	if wait != 0 {
		t.Fatalf("third wait=%v want 0", wait)
	}
}

func TestRedisLimiter_Tomar_DailyQuota(t *testing.T) {
	client := newLimiterTestClient(t)
	limiter := NewRedisLimiter(client)
	ctx := context.Background()
	ruc := uniqueRUC(t)

	limit := ports.SunatLimit{Namespace: ruc, RUC: ruc, MinInterval: time.Nanosecond, MaxEnviosDia: 1}
	if wait, err := limiter.Tomar(ctx, limit); err != nil || wait != 0 {
		t.Fatalf("first wait=%v err=%v", wait, err)
	}
	wait, err := limiter.Tomar(ctx, limit)
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if wait <= 0 {
		t.Fatalf("second wait=%v want >0 (cuota diaria)", wait)
	}
}

func TestRedisLimiter_Permitir(t *testing.T) {
	client := newLimiterTestClient(t)
	limiter := NewRedisLimiter(client)
	ctx := context.Background()
	key := "http-" + uniqueRUC(t)

	ok, retry, err := limiter.Permitir(ctx, key, 2, time.Minute)
	if err != nil || !ok || retry != 0 {
		t.Fatalf("first ok=%v retry=%v err=%v", ok, retry, err)
	}
	ok, _, err = limiter.Permitir(ctx, key, 2, time.Minute)
	if err != nil || !ok {
		t.Fatalf("second ok=%v err=%v", ok, err)
	}
	ok, retry, err = limiter.Permitir(ctx, key, 2, time.Minute)
	if err != nil {
		t.Fatalf("third err=%v", err)
	}
	if ok {
		t.Fatal("third should be blocked")
	}
	if retry <= 0 {
		t.Fatalf("retry=%v want >0", retry)
	}
}

func TestRedisLimiter_Tomar_GlobalLimit(t *testing.T) {
	client := newLimiterTestClient(t)
	limiter := NewRedisLimiter(client)
	ctx := context.Background()

	ns := uniqueRUC(t)
	limit := ports.SunatLimit{Namespace: ns, RUC: ns, MinInterval: time.Nanosecond, GlobalMaxPerMin: 1}
	if wait, err := limiter.Tomar(ctx, limit); err != nil || wait != 0 {
		t.Fatalf("first wait=%v err=%v", wait, err)
	}
	wait, err := limiter.Tomar(ctx, limit)
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if wait <= 0 {
		t.Fatalf("second wait=%v want >0 (límite global)", wait)
	}
}
