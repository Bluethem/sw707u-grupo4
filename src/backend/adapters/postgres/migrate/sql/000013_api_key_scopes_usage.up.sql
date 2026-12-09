-- API keys con scopes y cuota diaria; métricas de consumo por empresa.
-- Idempotente: el runner vuelve a ejecutar este archivo en cada arranque.

ALTER TABLE api_keys
  ADD COLUMN IF NOT EXISTS scopes JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE api_keys
  ADD COLUMN IF NOT EXISTS daily_request_limit INT NOT NULL DEFAULT 1000;

ALTER TABLE api_keys
  DROP CONSTRAINT IF EXISTS api_keys_daily_request_limit_check;

ALTER TABLE api_keys
  ADD CONSTRAINT api_keys_daily_request_limit_check
  CHECK (daily_request_limit > 0);

-- Las keys existentes conservan la superficie de negocio que ya usaban, pero
-- dejan de ser administradores: el rol de máquina ahora es "integracion".
UPDATE api_keys
SET scopes = '["comprobantes:write","comprobantes:read","catalogo:read","catalogo:write","clientes:write","clientes:read"]'::jsonb
WHERE scopes = '[]'::jsonb;

-- Consultas de consumo diario: comprobantes emitidos por empresa.
CREATE INDEX IF NOT EXISTS idx_comprobantes_empresa_creado
  ON comprobantes (empresa_id, creado_en);

-- Envíos a SUNAT encolados por empresa (proxy de envíos del día).
CREATE INDEX IF NOT EXISTS idx_outbox_comprobante
  ON outbox_envios (comprobante_id);
