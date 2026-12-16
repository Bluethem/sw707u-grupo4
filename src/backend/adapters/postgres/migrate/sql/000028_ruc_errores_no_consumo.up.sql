-- Los errores (token inválido, cuota, red) ya no cuentan como consumo: se
-- descuentan del total histórico de cada proveedor (y de la base del cupo
-- reportado, que se mide sobre ese mismo total).
UPDATE ruc_proveedores
SET consultas = GREATEST(consultas - errores, 0),
    cupo_reportado_base = GREATEST(cupo_reportado_base - errores, 0);
