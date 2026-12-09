-- Auditoría de acciones del superadmin de plataforma.

CREATE TABLE IF NOT EXISTS auditoria_plataforma (
  id          TEXT PRIMARY KEY,
  actor_id    TEXT NOT NULL,
  actor_email TEXT NOT NULL DEFAULT '',
  accion      TEXT NOT NULL,
  entidad     TEXT NOT NULL,
  entidad_id  TEXT NOT NULL DEFAULT '',
  detalle     JSONB NOT NULL DEFAULT '{}'::jsonb,
  creado_en   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_auditoria_plataforma_creado
  ON auditoria_plataforma (creado_en DESC);
