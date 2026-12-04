-- Copia de los datos del producto en cada línea del comprobante.
-- El XML UBL exige descripción (cac:Item/cbc:Description) y unidad
-- (InvoicedQuantity@unitCode), y deben conservarse tal como se emitieron
-- aunque el producto se edite o elimine después.
-- Idempotente: las migraciones se ejecutan completas en cada arranque.

ALTER TABLE comprobante_lineas ADD COLUMN IF NOT EXISTS codigo      TEXT NOT NULL DEFAULT '';
ALTER TABLE comprobante_lineas ADD COLUMN IF NOT EXISTS descripcion TEXT NOT NULL DEFAULT '';
ALTER TABLE comprobante_lineas ADD COLUMN IF NOT EXISTS unidad      TEXT NOT NULL DEFAULT 'NIU';

-- Completa líneas antiguas con los datos actuales del catálogo (solo las vacías).
UPDATE comprobante_lineas cl
SET codigo = p.codigo,
    descripcion = p.descripcion,
    unidad = p.unidad
FROM comprobantes c, productos p
WHERE cl.comprobante_id = c.id
  AND p.empresa_id = c.empresa_id
  AND p.id = cl.producto_id
  AND cl.descripcion = '';
