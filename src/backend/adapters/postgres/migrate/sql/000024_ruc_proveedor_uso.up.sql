-- Uso diario de cada fuente de consulta RUC (día de Lima), por origen:
-- 'alta' (solicitudes de acceso) o 'prueba' (panel del superadmin).
CREATE TABLE IF NOT EXISTS ruc_proveedor_uso (
  proveedor      TEXT NOT NULL,
  dia            DATE NOT NULL,
  origen         TEXT NOT NULL,
  consultas      INT NOT NULL DEFAULT 0,
  exitos         INT NOT NULL DEFAULT 0,
  no_encontrados INT NOT NULL DEFAULT 0,
  errores        INT NOT NULL DEFAULT 0,
  PRIMARY KEY (proveedor, dia, origen)
);

-- Cupo mensual propio: al alcanzarlo el proveedor se salta en el alta.
ALTER TABLE ruc_proveedores ADD COLUMN IF NOT EXISTS cupo_mensual INT;
