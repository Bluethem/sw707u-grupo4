-- Correo transaccional (Resend) e invitaciones con token.

CREATE TABLE IF NOT EXISTS email_outbox (
  id              TEXT PRIMARY KEY,
  to_email        TEXT NOT NULL,
  subject         TEXT NOT NULL,
  html            TEXT NOT NULL,
  text            TEXT NOT NULL DEFAULT '',
  idempotency_key TEXT NOT NULL UNIQUE,
  estado          TEXT NOT NULL DEFAULT 'pending'
                  CHECK (estado IN ('pending', 'processing', 'done', 'failed')),
  intentos        INT NOT NULL DEFAULT 0,
  disponible_en   TIMESTAMPTZ NOT NULL DEFAULT now(),
  ultimo_error    TEXT NOT NULL DEFAULT '',
  creado_en       TIMESTAMPTZ NOT NULL DEFAULT now(),
  actualizado_en  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_email_outbox_claim
  ON email_outbox (estado, disponible_en)
  WHERE estado = 'pending';

CREATE TABLE IF NOT EXISTS invitaciones (
  id          TEXT PRIMARY KEY,
  empresa_id  TEXT NOT NULL REFERENCES empresas(id),
  usuario_id  TEXT NOT NULL REFERENCES usuarios(id),
  email       TEXT NOT NULL,
  rol         TEXT NOT NULL,
  token_hash  TEXT NOT NULL UNIQUE,
  expira_en   TIMESTAMPTZ NOT NULL,
  usado_en    TIMESTAMPTZ,
  creado_por  TEXT NOT NULL,
  creado_en   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_invitaciones_usuario
  ON invitaciones (usuario_id);
