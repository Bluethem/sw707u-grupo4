-- Fase multi-tenant: credenciales SUNAT por empresa y API keys para terceros.

CREATE TABLE IF NOT EXISTS empresa_sunat_credenciales (
  empresa_id           TEXT PRIMARY KEY REFERENCES empresas(id),
  ruc                  TEXT NOT NULL UNIQUE,
  sol_user             TEXT NOT NULL,
  sol_password_enc     BYTEA NOT NULL,
  cert_pfx_enc         BYTEA NOT NULL,
  cert_password_enc    BYTEA NOT NULL,
  env                  TEXT NOT NULL DEFAULT 'beta' CHECK (env IN ('beta', 'production')),
  min_interval_seconds INT NOT NULL DEFAULT 30 CHECK (min_interval_seconds >= 1),
  max_envios_dia       INT NOT NULL DEFAULT 200 CHECK (max_envios_dia > 0),
  activo               BOOLEAN NOT NULL DEFAULT true,
  actualizado_en       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS api_keys (
  id                 TEXT PRIMARY KEY,
  empresa_id         TEXT NOT NULL REFERENCES empresas(id),
  nombre             TEXT NOT NULL DEFAULT '',
  key_hash           TEXT NOT NULL UNIQUE,
  key_prefix         TEXT NOT NULL DEFAULT '',
  rate_limit_per_min INT NOT NULL DEFAULT 60 CHECK (rate_limit_per_min > 0),
  activo             BOOLEAN NOT NULL DEFAULT true,
  creado_en          TIMESTAMPTZ NOT NULL DEFAULT now(),
  ultimo_uso_en      TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_api_keys_empresa ON api_keys (empresa_id);
