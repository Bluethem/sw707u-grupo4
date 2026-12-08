-- Almacenamiento durable de XML/PDF/CDR cuando no se usa un filesystem compartido.
CREATE TABLE IF NOT EXISTS blobs (
  key            TEXT PRIMARY KEY,
  data           BYTEA NOT NULL,
  actualizado_en TIMESTAMPTZ NOT NULL DEFAULT now()
);
