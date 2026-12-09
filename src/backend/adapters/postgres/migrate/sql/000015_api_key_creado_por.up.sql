-- Auditoría de API keys: quién la creó. La key sigue perteneciendo a la
-- empresa; este campo es solo trazabilidad, nunca autenticación.

ALTER TABLE api_keys
  ADD COLUMN IF NOT EXISTS creado_por TEXT REFERENCES usuarios(id);

CREATE INDEX IF NOT EXISTS idx_api_keys_creado_por
  ON api_keys (creado_por);
