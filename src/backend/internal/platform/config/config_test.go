package config_test

import (
	"bytes"
	"encoding/base64"
	"testing"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/config"
)

func TestLoad_DefaultsAndEnv(t *testing.T) {
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("DATABASE_URL", "postgres://ff:ff@localhost:5432/flowfacture?sslmode=disable")
	t.Setenv("REDIS_URL", "redis://127.0.0.1:6379/0")
	t.Setenv("SESSION_TTL", "30m")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTPAddr != ":9090" {
		t.Fatalf("HTTPAddr=%q", cfg.HTTPAddr)
	}
	if cfg.DatabaseURL == "" {
		t.Fatal("DatabaseURL empty")
	}
	if cfg.RedisURL != "redis://127.0.0.1:6379/0" {
		t.Fatalf("RedisURL=%q", cfg.RedisURL)
	}
	if cfg.SessionTTL != 30*time.Minute {
		t.Fatalf("SessionTTL=%v want 30m", cfg.SessionTTL)
	}
}

func TestLoad_DefaultHTTPAddr(t *testing.T) {
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("PORT", "")
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("REDIS_URL", "redis://localhost:6379/0")
	t.Setenv("SESSION_TTL", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("default HTTPAddr=%q want :8080", cfg.HTTPAddr)
	}
}

func TestLoad_DefaultSessionTTL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("REDIS_URL", "redis://localhost:6379/0")
	t.Setenv("SESSION_TTL", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.SessionTTL != 8*time.Hour {
		t.Fatalf("default SessionTTL=%v want 8h", cfg.SessionTTL)
	}
}

func TestLoad_AllowsMissingRedisURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("REDIS_URL", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.RedisURL != "" {
		t.Fatalf("RedisURL=%q want empty", cfg.RedisURL)
	}
}

func TestConfig_ValidateAPI_RequiresRedisURL(t *testing.T) {
	cfg := config.Config{DatabaseURL: "postgres://x", RedisURL: ""}
	if err := cfg.ValidateAPI(); err == nil {
		t.Fatal("expected error when REDIS_URL missing")
	}
}

func TestLoad_WorkerDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("REDIS_URL", "redis://localhost:6379/0")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.WorkerPollInterval != time.Second {
		t.Fatalf("WorkerPollInterval=%v want 1s", cfg.WorkerPollInterval)
	}
	if cfg.WorkerBatchSize != 10 {
		t.Fatalf("WorkerBatchSize=%d want 10", cfg.WorkerBatchSize)
	}
	if cfg.WorkerMaxIntentos != 5 {
		t.Fatalf("WorkerMaxIntentos=%d want 5", cfg.WorkerMaxIntentos)
	}
	if cfg.WorkerBackoffBase != time.Second {
		t.Fatalf("WorkerBackoffBase=%v want 1s", cfg.WorkerBackoffBase)
	}
	if cfg.SunatFakeMode != "accept" {
		t.Fatalf("SunatFakeMode=%q want accept", cfg.SunatFakeMode)
	}
}

func TestLoad_WorkerEnvOverrides(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("REDIS_URL", "redis://localhost:6379/0")
	t.Setenv("WORKER_POLL_INTERVAL", "2s")
	t.Setenv("WORKER_BATCH_SIZE", "25")
	t.Setenv("WORKER_MAX_INTENTOS", "3")
	t.Setenv("WORKER_BACKOFF_BASE", "500ms")
	t.Setenv("SUNAT_FAKE_MODE", "reject")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.WorkerPollInterval != 2*time.Second {
		t.Fatalf("WorkerPollInterval=%v", cfg.WorkerPollInterval)
	}
	if cfg.WorkerBatchSize != 25 || cfg.WorkerMaxIntentos != 3 {
		t.Fatalf("batch=%d max=%d", cfg.WorkerBatchSize, cfg.WorkerMaxIntentos)
	}
	if cfg.WorkerBackoffBase != 500*time.Millisecond {
		t.Fatalf("WorkerBackoffBase=%v", cfg.WorkerBackoffBase)
	}
	if cfg.SunatFakeMode != "reject" {
		t.Fatalf("SunatFakeMode=%q", cfg.SunatFakeMode)
	}
}

func TestConfig_HasSunatCreds(t *testing.T) {
	cfg := config.Config{}
	if cfg.HasSunatCreds() {
		t.Fatal("empty should be incomplete")
	}
	cfg = config.Config{
		SunatRUC: "20123456789", SunatSOLUser: "USER", SunatSOLPassword: "x",
		SunatCertPath: "/c.pfx", SunatCertPassword: "p",
	}
	if !cfg.HasSunatCreds() {
		t.Fatal("expected complete")
	}
}

func TestConfig_ResolveSunatEndpoint_FakeWhenIncomplete(t *testing.T) {
	cfg := config.Config{SunatEnv: "beta"}
	mode, url, err := cfg.ResolveSunatEndpoint()
	if err != nil || mode != "fake" || url != "" {
		t.Fatalf("mode=%q url=%q err=%v", mode, url, err)
	}
}

func TestConfig_ResolveSunatEndpoint_Beta(t *testing.T) {
	cfg := config.Config{
		SunatRUC: "20123456789", SunatSOLUser: "U", SunatSOLPassword: "p",
		SunatCertPath: "/c.pfx", SunatCertPassword: "x",
		SunatEnv: "beta",
	}
	mode, url, err := cfg.ResolveSunatEndpoint()
	if err != nil {
		t.Fatal(err)
	}
	if mode != "beta" || url != config.DefaultSunatBetaURL {
		t.Fatalf("mode=%q url=%q", mode, url)
	}
}

func TestConfig_ResolveSunatEndpoint_ProductionRequiresAllow(t *testing.T) {
	cfg := config.Config{
		SunatRUC: "20123456789", SunatSOLUser: "U", SunatSOLPassword: "p",
		SunatCertPath: "/c.pfx", SunatCertPassword: "x",
		SunatEnv: "production", SunatAllowProduction: false,
	}
	if _, _, err := cfg.ResolveSunatEndpoint(); err == nil {
		t.Fatal("expected error without allow flag")
	}
	cfg.SunatAllowProduction = true
	mode, url, err := cfg.ResolveSunatEndpoint()
	if err != nil || mode != "production" || url != config.DefaultSunatProdURL {
		t.Fatalf("mode=%q url=%q err=%v", mode, url, err)
	}
}

func TestLoad_SunatMinIntervalDefault(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("SUNAT_MIN_INTERVAL", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SunatMinInterval != 30*time.Second {
		t.Fatalf("SunatMinInterval=%v", cfg.SunatMinInterval)
	}
}

func TestLoad_SecretsMasterKey(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("SECRETS_MASTER_KEY", "clave-configurada")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SecretsMasterKey != "clave-configurada" {
		t.Fatalf("SecretsMasterKey=%q", cfg.SecretsMasterKey)
	}
}

func TestLoad_SunatGlobalMaxPerMin(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("SUNAT_GLOBAL_MAX_PER_MIN", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SunatGlobalMaxPerMin != 2 {
		t.Fatalf("default SunatGlobalMaxPerMin=%d want 2", cfg.SunatGlobalMaxPerMin)
	}
	t.Setenv("SUNAT_GLOBAL_MAX_PER_MIN", "5")
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SunatGlobalMaxPerMin != 5 {
		t.Fatalf("SunatGlobalMaxPerMin=%d want 5", cfg.SunatGlobalMaxPerMin)
	}
}

func TestLoad_RateLimits(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("RATE_LIMIT_PER_MIN", "")
	t.Setenv("PUBLIC_RATE_LIMIT_PER_MIN", "")
	t.Setenv("LOGIN_RATE_LIMIT_PER_MIN", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RateLimitPerMin != 120 || cfg.PublicRateLimitPerMin != 20 || cfg.LoginRateLimitPerMin != 10 {
		t.Fatalf("defaults api=%d public=%d login=%d", cfg.RateLimitPerMin, cfg.PublicRateLimitPerMin, cfg.LoginRateLimitPerMin)
	}

	t.Setenv("RATE_LIMIT_PER_MIN", "5")
	t.Setenv("PUBLIC_RATE_LIMIT_PER_MIN", "6")
	t.Setenv("LOGIN_RATE_LIMIT_PER_MIN", "7")
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RateLimitPerMin != 5 || cfg.PublicRateLimitPerMin != 6 || cfg.LoginRateLimitPerMin != 7 {
		t.Fatalf("overrides api=%d public=%d login=%d", cfg.RateLimitPerMin, cfg.PublicRateLimitPerMin, cfg.LoginRateLimitPerMin)
	}
}

func TestLoad_BlobBackend(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("BLOB_BACKEND", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BlobBackend != "fs" {
		t.Fatalf("default BlobBackend=%q want fs", cfg.BlobBackend)
	}
	t.Setenv("BLOB_BACKEND", "postgres")
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BlobBackend != "postgres" {
		t.Fatalf("BlobBackend=%q want postgres", cfg.BlobBackend)
	}
}

func TestLoad_HTTPAddrFromPORT(t *testing.T) {
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("PORT", "3000")
	t.Setenv("DATABASE_URL", "postgres://x")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":3000" {
		t.Fatalf("HTTPAddr=%q want :3000", cfg.HTTPAddr)
	}
}

func TestLoad_WorkerPaused(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("WORKER_PAUSED", "true")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.WorkerPaused {
		t.Fatal("WorkerPaused=false want true")
	}
}

func TestLoad_SunatAllowFake(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("SUNAT_ALLOW_FAKE", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.SunatAllowFake {
		t.Fatal("default SunatAllowFake=false want true")
	}
	t.Setenv("SUNAT_ALLOW_FAKE", "false")
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SunatAllowFake {
		t.Fatal("SunatAllowFake=true want false")
	}
}

func TestConfig_ValidateSecrets(t *testing.T) {
	valid := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x01}, 32))
	cases := []struct {
		name    string
		key     string
		wantErr bool
	}{
		{name: "missing", key: "", wantErr: true},
		{name: "not base64", key: "no-es-base64!!", wantErr: true},
		{name: "wrong size", key: base64.StdEncoding.EncodeToString([]byte("corta")), wantErr: true},
		{name: "valid", key: valid, wantErr: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Config{SecretsMasterKey: tc.key}
			err := cfg.ValidateSecrets()
			if tc.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
