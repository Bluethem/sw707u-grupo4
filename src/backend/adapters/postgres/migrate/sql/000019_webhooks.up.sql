-- Webhooks por API key y log de entregas.

ALTER TABLE api_keys
  ADD COLUMN IF NOT EXISTS webhook_url TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS webhook_secret TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS webhook_events JSONB NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN IF NOT EXISTS webhook_activo BOOLEAN NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS webhook_entregas (
  id               TEXT PRIMARY KEY,
  api_key_id       TEXT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
  empresa_id       TEXT NOT NULL,
  evento           TEXT NOT NULL,
  comprobante_id   TEXT,
  url              TEXT NOT NULL,
  secret           TEXT NOT NULL,
  payload          JSONB NOT NULL,
  estado           TEXT NOT NULL DEFAULT 'pending'
                   CHECK (estado IN ('pending', 'processing', 'done', 'failed')),
  intentos         INT NOT NULL DEFAULT 0,
  disponible_en    TIMESTAMPTZ NOT NULL DEFAULT now(),
  ultimo_error     TEXT NOT NULL DEFAULT '',
  respuesta_status INT NOT NULL DEFAULT 0,
  creado_en        TIMESTAMPTZ NOT NULL DEFAULT now(),
  actualizado_en   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_webhook_entregas_claim
  ON webhook_entregas (estado, disponible_en)
  WHERE estado = 'pending';

CREATE INDEX IF NOT EXISTS idx_webhook_entregas_key
  ON webhook_entregas (api_key_id, creado_en DESC);
