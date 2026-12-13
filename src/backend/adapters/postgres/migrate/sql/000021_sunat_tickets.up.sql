-- Resumen diario (RC) y comunicación de baja (RA) reales: SUNAT los recibe con
-- sendSummary, responde un ticket y el resultado se consulta con getStatus.

-- El ID RC-AAAAMMDD-n usa la fecha de GENERACIÓN y el correlativo es único por
-- emisor y día de generación (no por fecha de las boletas, como antes).
ALTER TABLE resumenes_diarios
  ADD COLUMN IF NOT EXISTS generado DATE,
  ADD COLUMN IF NOT EXISTS sunat_codigo TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS sunat_mensaje TEXT NOT NULL DEFAULT '';

UPDATE resumenes_diarios
SET generado = (creado_en AT TIME ZONE 'America/Lima')::date
WHERE generado IS NULL;

-- Solo la primera vez (el runner reejecuta todas las migraciones): mientras
-- exista la restricción vieja, se quita y se renumera lo existente, que nunca
-- llegó a SUNAT real.
DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'resumenes_diarios_empresa_id_fecha_correlativo_key'
  ) THEN
    ALTER TABLE resumenes_diarios
      DROP CONSTRAINT resumenes_diarios_empresa_id_fecha_correlativo_key;
    UPDATE resumenes_diarios r
    SET correlativo = n.rn
    FROM (
      SELECT id, row_number() OVER (PARTITION BY empresa_id, generado ORDER BY creado_en, id) AS rn
      FROM resumenes_diarios
    ) n
    WHERE n.id = r.id;
  END IF;
END $$;

ALTER TABLE resumenes_diarios
  ALTER COLUMN generado SET NOT NULL,
  ALTER COLUMN generado SET DEFAULT ((now() AT TIME ZONE 'America/Lima')::date);

CREATE UNIQUE INDEX IF NOT EXISTS uq_resumenes_generado_correlativo
  ON resumenes_diarios (empresa_id, generado, correlativo);

CREATE TABLE IF NOT EXISTS comunicaciones_baja (
  id             TEXT PRIMARY KEY,
  empresa_id     TEXT NOT NULL REFERENCES empresas(id),
  comprobante_id TEXT NOT NULL REFERENCES comprobantes(id),
  generado       DATE NOT NULL,
  correlativo    INT NOT NULL CHECK (correlativo > 0),
  estado         TEXT NOT NULL DEFAULT 'PENDIENTE'
                 CHECK (estado IN ('PENDIENTE','ENVIADO','ACEPTADO','RECHAZADO')),
  ticket         TEXT NOT NULL DEFAULT '',
  sunat_codigo   TEXT NOT NULL DEFAULT '',
  sunat_mensaje  TEXT NOT NULL DEFAULT '',
  creado_en      TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (empresa_id, generado, correlativo)
);

-- Una sola comunicación viva por factura; las rechazadas quedan de historial.
CREATE UNIQUE INDEX IF NOT EXISTS uq_baja_viva_por_comprobante
  ON comunicaciones_baja (comprobante_id)
  WHERE estado IN ('PENDIENTE','ENVIADO','ACEPTADO');
