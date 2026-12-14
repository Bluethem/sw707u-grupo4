-- Logo de cada empresa: lo sube su administrador y se muestra en la barra
-- superior de sus usuarios (administrador y cajeros). Imagen pequeña en data URL.
CREATE TABLE IF NOT EXISTS empresa_logos (
  empresa_id     TEXT PRIMARY KEY REFERENCES empresas(id) ON DELETE CASCADE,
  logo           TEXT NOT NULL,
  actualizado_en TIMESTAMPTZ NOT NULL DEFAULT now()
);
