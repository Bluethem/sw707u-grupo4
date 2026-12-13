-- Límite diario por proveedor y consumo informado por el proveedor (cabeceras
-- de Zodipe o lo que el superadmin anota desde el panel web del proveedor).
-- Los topes de desarrollo se fijan solo al crear las columnas: el runner
-- repite las migraciones y no debe pisar lo que el superadmin cambie después.
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema() AND table_name = 'ruc_proveedores' AND column_name = 'limite_diario'
  ) THEN
    ALTER TABLE ruc_proveedores
      ADD COLUMN limite_diario INT,
      ADD COLUMN cupo_reportado_total INT,
      ADD COLUMN cupo_reportado_restante INT,
      ADD COLUMN cupo_reportado_en TIMESTAMPTZ,
      ADD COLUMN cupo_reportado_fuente TEXT NOT NULL DEFAULT '',
      -- consultas totales al momento del reporte, para estimar lo que queda.
      ADD COLUMN cupo_reportado_base BIGINT NOT NULL DEFAULT 0;

    -- Topes conservadores mientras se desarrolla (planes gratis: ApiPeruDev
    -- según su panel, Factiliza 100/mes, Zodipe 300/mes).
    UPDATE ruc_proveedores SET limite_diario = 10, cupo_mensual = COALESCE(cupo_mensual, 30) WHERE id = 'apiperu';
    UPDATE ruc_proveedores SET limite_diario = 10, cupo_mensual = COALESCE(cupo_mensual, 30) WHERE id = 'factiliza';
    UPDATE ruc_proveedores SET limite_diario = 15, cupo_mensual = COALESCE(cupo_mensual, 90) WHERE id = 'zodipe';
  END IF;
END $$;
