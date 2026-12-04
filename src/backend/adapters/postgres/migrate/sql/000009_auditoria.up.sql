-- Bitácora de auditoría (semana 15): quién cambió qué en usuarios, cuentas y
-- empresa, y los intentos de inicio de sesión. Solo se inserta; nunca se
-- actualiza ni se borra desde la aplicación.
-- Idempotente: las migraciones se ejecutan completas en cada arranque.

CREATE TABLE IF NOT EXISTS auditoria (
  id            BIGSERIAL PRIMARY KEY,
  empresa_id    TEXT NOT NULL REFERENCES empresas(id),
  actor_id      TEXT NOT NULL DEFAULT '',
  accion        TEXT NOT NULL,
  recurso_tipo  TEXT NOT NULL DEFAULT '',
  recurso_id    TEXT NOT NULL DEFAULT '',
  detalle       JSONB NOT NULL DEFAULT '{}'::jsonb,
  creado_en     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_auditoria_empresa_id
  ON auditoria (empresa_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_auditoria_empresa_accion
  ON auditoria (empresa_id, accion, id DESC);
