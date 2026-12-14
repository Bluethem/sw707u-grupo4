-- Notas de crédito electrónicas (tipo 07) y devolución de stock al anular o
-- al aceptar una nota de crédito. Idempotente.

-- ----------------------------------------------------------- comprobantes
ALTER TABLE comprobantes DROP CONSTRAINT IF EXISTS comprobantes_tipo_check;
ALTER TABLE comprobantes ADD CONSTRAINT comprobantes_tipo_check
  CHECK (tipo IN ('boleta', 'factura', 'nota_credito'));

ALTER TABLE comprobantes ADD COLUMN IF NOT EXISTS ref_comprobante_id TEXT REFERENCES comprobantes(id);
ALTER TABLE comprobantes ADD COLUMN IF NOT EXISTS nc_motivo TEXT NOT NULL DEFAULT '';
ALTER TABLE comprobantes ADD COLUMN IF NOT EXISTS nc_sustento TEXT NOT NULL DEFAULT '';
-- Última respuesta de SUNAT (código y mensaje de la constancia o del error).
ALTER TABLE comprobantes ADD COLUMN IF NOT EXISTS sunat_codigo TEXT NOT NULL DEFAULT '';
ALTER TABLE comprobantes ADD COLUMN IF NOT EXISTS sunat_mensaje TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_comprobantes_ref ON comprobantes (ref_comprobante_id)
  WHERE ref_comprobante_id IS NOT NULL;

-- Línea de la factura/boleta original que acredita cada línea de la nota.
ALTER TABLE comprobante_lineas ADD COLUMN IF NOT EXISTS ref_linea_id BIGINT REFERENCES comprobante_lineas(id);

ALTER TABLE series_correlativos DROP CONSTRAINT IF EXISTS series_correlativos_tipo_check;
ALTER TABLE series_correlativos ADD CONSTRAINT series_correlativos_tipo_check
  CHECK (tipo IN ('boleta', 'factura', 'nota_credito'));

-- Series de notas de crédito: FC01 (de facturas) y BC01 (de boletas).
INSERT INTO series_correlativos (empresa_id, tipo, serie, siguiente, activa)
SELECT id, 'nota_credito', 'FC01', 1, true FROM empresas
ON CONFLICT DO NOTHING;
INSERT INTO series_correlativos (empresa_id, tipo, serie, siguiente, activa)
SELECT id, 'nota_credito', 'BC01', 1, true FROM empresas
ON CONFLICT DO NOTHING;

-- ----------------------------------------------------------- stock
ALTER TABLE stock_movimientos DROP CONSTRAINT IF EXISTS stock_movimientos_tipo_check;
ALTER TABLE stock_movimientos ADD CONSTRAINT stock_movimientos_tipo_check
  CHECK (tipo IN ('inicial', 'entrada', 'salida', 'venta', 'devolucion'));
ALTER TABLE stock_movimientos ADD COLUMN IF NOT EXISTS comprobante_id TEXT;
-- Un comprobante mueve cada producto una sola vez por tipo: reponer dos veces
-- el stock de la misma anulación es imposible.
CREATE UNIQUE INDEX IF NOT EXISTS uq_stock_mov_comprobante
  ON stock_movimientos (comprobante_id, producto_id, tipo) WHERE comprobante_id IS NOT NULL;

-- ----------------------------------------------------------- catálogo 09
ALTER TABLE catalogo_sunat DROP CONSTRAINT IF EXISTS catalogo_sunat_catalogo_check;
ALTER TABLE catalogo_sunat ADD CONSTRAINT catalogo_sunat_catalogo_check
  CHECK (catalogo IN ('03', '07', '09'));

INSERT INTO catalogo_sunat (catalogo, codigo, descripcion, soportado, habilitado, oficial, orden) VALUES
  ('09','01','Anulación de la operación', true, true, true, 1),
  ('09','02','Anulación por error en el RUC', false, false, true, 2),
  ('09','03','Corrección por error en la descripción', false, false, true, 3),
  ('09','04','Descuento global', false, false, true, 4),
  ('09','05','Descuento por ítem', false, false, true, 5),
  ('09','06','Devolución total', true, true, true, 6),
  ('09','07','Devolución por ítem', true, true, true, 7),
  ('09','08','Bonificación', false, false, true, 8),
  ('09','09','Disminución en el valor', false, false, true, 9),
  ('09','10','Otros conceptos', false, false, true, 10),
  ('09','11','Ajustes de operaciones de exportación', false, false, true, 11),
  ('09','12','Ajustes afectos al IVAP', false, false, true, 12),
  ('09','13','Ajustes - montos y/o fechas de pago', false, false, true, 13)
ON CONFLICT (catalogo, codigo) DO NOTHING;
