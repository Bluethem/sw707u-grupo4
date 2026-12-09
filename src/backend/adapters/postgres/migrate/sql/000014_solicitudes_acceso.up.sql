-- Solicitudes de acceso de empresas externas (API-as-a-service).
-- Idempotente: el runner re-ejecuta todas las migraciones en cada arranque.

CREATE TABLE IF NOT EXISTS solicitudes_acceso (
  id             TEXT PRIMARY KEY,
  ruc            TEXT NOT NULL,
  razon_social   TEXT NOT NULL,
  admin_nombre   TEXT NOT NULL,
  admin_email    TEXT NOT NULL,
  estado         TEXT NOT NULL DEFAULT 'pendiente'
                 CHECK (estado IN ('pendiente', 'aprobada', 'rechazada')),
  motivo_rechazo TEXT NOT NULL DEFAULT '',
  revisado_por   TEXT,
  revisado_en    TIMESTAMPTZ,
  creado_en      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_solicitudes_estado
  ON solicitudes_acceso (estado, creado_en);

-- Una empresa o un correo no pueden tener dos solicitudes pendientes a la vez.
CREATE UNIQUE INDEX IF NOT EXISTS uq_solicitudes_pendientes_ruc
  ON solicitudes_acceso (ruc) WHERE estado = 'pendiente';

CREATE UNIQUE INDEX IF NOT EXISTS uq_solicitudes_pendientes_email
  ON solicitudes_acceso (admin_email) WHERE estado = 'pendiente';
