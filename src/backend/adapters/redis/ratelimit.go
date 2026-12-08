package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	redislib "github.com/redis/go-redis/v9"
)

const sunatLimitScript = `
local now = tonumber(ARGV[1])
local interval = tonumber(ARGV[2])
local maxDia = tonumber(ARGV[3])
local maxGlobal = tonumber(ARGV[4])

if maxGlobal > 0 then
  local g = tonumber(redis.call('GET', KEYS[3]) or '0')
  if g >= maxGlobal then
    return 60000 - (now % 60000)
  end
end

if maxDia > 0 then
  local d = tonumber(redis.call('GET', KEYS[2]) or '0')
  if d >= maxDia then
    return 86400000 - (now % 86400000)
  end
end

local last = redis.call('GET', KEYS[1])
if last then
  local elapsed = now - tonumber(last)
  if elapsed < interval then
    return interval - elapsed
  end
end

redis.call('SET', KEYS[1], now, 'PX', interval)
redis.call('INCR', KEYS[2])
redis.call('EXPIRE', KEYS[2], 172800)
redis.call('INCR', KEYS[3])
redis.call('EXPIRE', KEYS[3], 120)
return 0
`

const httpLimitScript = `
local current = redis.call('INCR', KEYS[1])
if current == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[2])
end
if current > tonumber(ARGV[1]) then
  return redis.call('PTTL', KEYS[1])
end
return 0
`

type RedisLimiter struct {
	client     redislib.Scripter
	script     *redislib.Script
	httpScript *redislib.Script
}

func NewRedisLimiter(client redislib.Scripter) *RedisLimiter {
	return &RedisLimiter{
		client:     client,
		script:     redislib.NewScript(sunatLimitScript),
		httpScript: redislib.NewScript(httpLimitScript),
	}
}

func (l *RedisLimiter) Permitir(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	if limit <= 0 || window <= 0 {
		return true, 0, nil
	}
	ms, err := l.httpScript.Run(ctx, l.client, []string{"rl:http:" + key}, limit, window.Milliseconds()).Int64()
	if err != nil {
		return false, 0, fmt.Errorf("http rate limit: %w", err)
	}
	if ms <= 0 {
		return true, 0, nil
	}
	return false, time.Duration(ms) * time.Millisecond, nil
}

func (l *RedisLimiter) Tomar(ctx context.Context, limit ports.SunatLimit) (time.Duration, error) {
	interval := limit.MinInterval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	intervalMs := interval.Milliseconds()
	if intervalMs < 1 {
		intervalMs = 1
	}
	namespace := limit.Namespace
	if namespace == "" {
		namespace = "default"
	}
	now := time.Now()
	keys := []string{
		"sunat:{rl}:" + namespace + ":ruc:" + limit.RUC,
		"sunat:{rl}:" + namespace + ":dia:" + limit.RUC + ":" + now.UTC().Format("20060102"),
		"sunat:{rl}:" + namespace + ":global:" + now.UTC().Format("200601021504"),
	}
	args := []interface{}{
		now.UnixMilli(),
		intervalMs,
		limit.MaxEnviosDia,
		limit.GlobalMaxPerMin,
	}
	ms, err := l.script.Run(ctx, l.client, keys, args...).Int64()
	if err != nil {
		return 0, fmt.Errorf("sunat rate limit: %w", err)
	}
	if ms <= 0 {
		return 0, nil
	}
	return time.Duration(ms) * time.Millisecond, nil
}

var _ ports.RateLimiter = (*RedisLimiter)(nil)
