-- Proveedores externos de consulta RUC (SUNAT no tiene API pública de RUC).
-- El superadmin los activa, ordena y les carga el token (cifrado AES-GCM).
CREATE TABLE IF NOT EXISTS ruc_proveedores (
  id              TEXT PRIMARY KEY,
  activo          BOOLEAN NOT NULL DEFAULT false,
  prioridad       INT NOT NULL DEFAULT 100,
  token_enc       BYTEA,
  token_final     TEXT NOT NULL DEFAULT '',
  consultas       BIGINT NOT NULL DEFAULT 0,
  errores         BIGINT NOT NULL DEFAULT 0,
  ultimo_uso      TIMESTAMPTZ,
  ultimo_error    TEXT NOT NULL DEFAULT '',
  ultimo_error_en TIMESTAMPTZ,
  actualizado_en  TIMESTAMPTZ NOT NULL DEFAULT now(),
  actualizado_por TEXT NOT NULL DEFAULT ''
);

INSERT INTO ruc_proveedores (id, prioridad) VALUES
  ('demo', 0), ('apiperu', 10), ('factiliza', 20), ('zodipe', 30)
ON CONFLICT (id) DO NOTHING;
