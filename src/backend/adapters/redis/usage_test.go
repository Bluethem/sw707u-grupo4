package redis

import (
	"context"
	"testing"
	"time"
)

func TestUsoStore_CuotaYConsumo(t *testing.T) {
	client := newLimiterTestClient(t)
	store := NewUsoStore(client)
	ctx := context.Background()
	keyID := uniqueRUC(t)
	t.Cleanup(func() {
		claves, err := client.Keys(context.Background(), "usage:key:"+keyID+":*").Result()
		if err == nil && len(claves) > 0 {
			_ = client.Del(context.Background(), claves...).Err()
		}
	})

	for i := 1; i <= 2; i++ {
		permitido, retry, err := store.TomarCuota(ctx, keyID, 2)
		if err != nil || !permitido || retry != 0 {
			t.Fatalf("peticion %d: permitido=%v retry=%v err=%v", i, permitido, retry, err)
		}
	}
	permitido, retry, err := store.TomarCuota(ctx, keyID, 2)
	if err != nil {
		t.Fatalf("TomarCuota: %v", err)
	}
	if permitido {
		t.Fatal("la tercera peticion debe exceder la cuota")
	}
	if retry <= 0 || retry > 24*time.Hour {
		t.Fatalf("retry=%v fuera de rango", retry)
	}

	for _, status := range []int{200, 404, 500, 429} {
		if err := store.Registrar(ctx, keyID, status); err != nil {
			t.Fatalf("Registrar(%d): %v", status, err)
		}
	}
	uso, err := store.Leer(ctx, keyID, time.Now())
	if err != nil {
		t.Fatalf("Leer: %v", err)
	}
	if uso.Requests != 3 {
		t.Fatalf("requests=%d want 3", uso.Requests)
	}
	if uso.S2xx != 1 || uso.S4xx != 1 || uso.S5xx != 1 || uso.S429 != 1 {
		t.Fatalf("uso=%+v", uso)
	}
}

func TestUsoStore_LimiteCeroNoRestringe(t *testing.T) {
	store := &UsoStore{}
	permitido, retry, err := store.TomarCuota(context.Background(), "k", 0)
	if err != nil || !permitido || retry != 0 {
		t.Fatalf("permitido=%v retry=%v err=%v", permitido, retry, err)
	}
}

func TestClaseStatus(t *testing.T) {
	casos := map[int]string{
		200: "2xx", 204: "2xx", 301: "2xx",
		400: "4xx", 404: "4xx",
		429: "429",
		500: "5xx", 503: "5xx",
	}
	for status, want := range casos {
		if got := claseStatus(status); got != want {
			t.Errorf("claseStatus(%d)=%q want %q", status, got, want)
		}
	}
}

func TestHastaMedianocheUTC(t *testing.T) {
	desde := time.Date(2026, 12, 9, 23, 0, 0, 0, time.UTC)
	if got := hastaMedianocheUTC(desde); got != time.Hour {
		t.Fatalf("restante=%v want 1h", got)
	}
}
