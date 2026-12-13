-- Alta de empresas: el solicitante confirma su correo, acepta la política de
-- privacidad (Ley 29733) y el RUC se contrasta con el padrón de SUNAT.

ALTER TABLE solicitudes_acceso
  ADD COLUMN IF NOT EXISTS email_verificado_en     TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS verificacion_token_hash TEXT,
  ADD COLUMN IF NOT EXISTS verificacion_expira_en  TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS consentimiento_en       TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS politica_version        TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS ruc_verificacion        JSONB;

-- Las solicitudes previas a este cambio no tenían verificación; se marcan como
-- verificadas para no bloquear su revisión. Solo una vez: después la columna
-- ya tiene valores y el runner reejecuta esta migración sin efecto.
UPDATE solicitudes_acceso
SET email_verificado_en = creado_en
WHERE email_verificado_en IS NULL
  AND verificacion_token_hash IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_solicitudes_verificacion_token
  ON solicitudes_acceso (verificacion_token_hash)
  WHERE verificacion_token_hash IS NOT NULL;

-- Padrón reducido del RUC publicado por SUNAT (se importa con cmd/padron-ruc).
CREATE TABLE IF NOT EXISTS padron_ruc (
  ruc           TEXT PRIMARY KEY,
  razon_social  TEXT NOT NULL,
  estado        TEXT NOT NULL,
  condicion     TEXT NOT NULL,
  direccion     TEXT NOT NULL DEFAULT '',
  ubigeo        TEXT NOT NULL DEFAULT '',
  importado_en  TIMESTAMPTZ NOT NULL DEFAULT now()
);
