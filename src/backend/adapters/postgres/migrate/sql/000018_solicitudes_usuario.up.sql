-- Solicitudes de desarrolladores para unirse a una empresa existente.
-- Las aprueba el administrador del tenant, no el superadmin.

CREATE TABLE IF NOT EXISTS solicitudes_usuario (
  id             TEXT PRIMARY KEY,
  empresa_id     TEXT NOT NULL REFERENCES empresas(id),
  nombre         TEXT NOT NULL,
  email          TEXT NOT NULL,
  estado         TEXT NOT NULL DEFAULT 'pendiente'
                 CHECK (estado IN ('pendiente', 'aprobada', 'rechazada')),
  motivo_rechazo TEXT NOT NULL DEFAULT '',
  revisado_por   TEXT,
  revisado_en    TIMESTAMPTZ,
  creado_en      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_solicitudes_usuario_empresa
  ON solicitudes_usuario (empresa_id, estado, creado_en);

CREATE UNIQUE INDEX IF NOT EXISTS uq_solicitudes_usuario_pendiente
  ON solicitudes_usuario (empresa_id, email) WHERE estado = 'pendiente';
