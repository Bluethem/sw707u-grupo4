package redis

import (
	"context"
	"fmt"
	"strconv"
	"time"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	redislib "github.com/redis/go-redis/v9"
)

const (
	usoTtl = 35 * 24 * time.Hour
	// TomarCuota incrementa el total y falla cuando supera el límite.
	usoCuotaScript = `
local actual = redis.call('INCR', KEYS[1])
if actual == 1 then
  redis.call('EXPIRE', KEYS[1], ARGV[2])
end
if actual > tonumber(ARGV[1]) then
  return 0
end
return 1
`
	usoDateLayout = "2006-01-02"
)

// UsoStore implementa platformauth.UsoStore sobre Redis.
type UsoStore struct {
	client redislib.Cmdable
	script *redislib.Script
}

func NewUsoStore(client redislib.Cmdable) *UsoStore {
	return &UsoStore{client: client, script: redislib.NewScript(usoCuotaScript)}
}

func (s *UsoStore) TomarCuota(ctx context.Context, keyID string, limite int) (bool, time.Duration, error) {
	if limite <= 0 {
		return true, 0, nil
	}
	hoy := time.Now().UTC()
	key := usoKey(keyID, hoy, "total")
	resultado, err := s.script.Run(ctx, s.client, []string{key}, limite, int(usoTtl.Seconds())).Int64()
	if err != nil {
		return false, 0, fmt.Errorf("cuota api key: %w", err)
	}
	if resultado == 1 {
		return true, 0, nil
	}
	return false, hastaMedianocheUTC(hoy), nil
}

func (s *UsoStore) Registrar(ctx context.Context, keyID string, status int) error {
	clase := claseStatus(status)
	hoy := time.Now().UTC()
	key := usoKey(keyID, hoy, clase)
	pipe := s.client.Pipeline()
	pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, usoTtl)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("registrar consumo api key: %w", err)
	}
	return nil
}

func (s *UsoStore) Leer(ctx context.Context, keyID string, dia time.Time) (platformauth.UsoDia, error) {
	claves := []string{
		usoKey(keyID, dia, "total"),
		usoKey(keyID, dia, "2xx"),
		usoKey(keyID, dia, "4xx"),
		usoKey(keyID, dia, "5xx"),
		usoKey(keyID, dia, "429"),
	}
	valores, err := s.client.MGet(ctx, claves...).Result()
	if err != nil {
		return platformauth.UsoDia{}, fmt.Errorf("leer consumo api key: %w", err)
	}
	uso := platformauth.UsoDia{}
	campos := []*int64{&uso.Requests, &uso.S2xx, &uso.S4xx, &uso.S5xx, &uso.S429}
	for i, valor := range valores {
		if str, ok := valor.(string); ok {
			if n, err := strconv.ParseInt(str, 10, 64); err == nil {
				*campos[i] = n
			}
		}
	}
	return uso, nil
}

func claseStatus(status int) string {
	switch {
	case status == 429:
		return "429"
	case status >= 200 && status < 300:
		return "2xx"
	case status >= 400 && status < 500:
		return "4xx"
	case status >= 500:
		return "5xx"
	default:
		return "2xx"
	}
}

func usoKey(keyID string, dia time.Time, clase string) string {
	return "usage:key:" + keyID + ":" + dia.UTC().Format(usoDateLayout) + ":" + clase
}

func hastaMedianocheUTC(desde time.Time) time.Duration {
	manana := time.Date(desde.Year(), desde.Month(), desde.Day(), 0, 0, 0, 0, time.UTC).Add(24 * time.Hour)
	return manana.Sub(desde)
}

var _ platformauth.UsoStore = (*UsoStore)(nil)
