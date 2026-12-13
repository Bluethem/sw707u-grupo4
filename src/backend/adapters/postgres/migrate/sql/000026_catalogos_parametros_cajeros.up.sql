-- Catálogos oficiales SUNAT administrados por el superadmin, parámetros de
-- plataforma y límite de cajeros por empresa. Idempotente: el runner repite
-- las migraciones y no debe pisar lo que el superadmin cambie después.

-- ----------------------------------------------------------- parámetros
CREATE TABLE IF NOT EXISTS parametros_plataforma (
  clave           TEXT PRIMARY KEY,
  valor           TEXT NOT NULL,
  tipo            TEXT NOT NULL CHECK (tipo IN ('entero', 'decimal')),
  minimo          NUMERIC,
  maximo          NUMERIC,
  grupo           TEXT NOT NULL DEFAULT '',
  descripcion     TEXT NOT NULL DEFAULT '',
  actualizado_en  TIMESTAMPTZ NOT NULL DEFAULT now(),
  actualizado_por TEXT
);

INSERT INTO parametros_plataforma (clave, valor, tipo, minimo, maximo, grupo, descripcion) VALUES
  ('empresas.max_cajeros_default', '5', 'entero', 0, 10000, 'Empresas',
   'Cajeros activos que puede tener una empresa nueva (0 = sin límite).'),
  ('catalogo.precio_minimo_default', '0.01', 'decimal', 0.01, 1000000, 'Catálogo de productos',
   'Precio mínimo por defecto de una empresa que aún no configura su catálogo.'),
  ('catalogo.carga_max_filas_default', '500', 'entero', 1, 100000, 'Catálogo de productos',
   'Filas por defecto en la carga masiva de productos.'),
  ('catalogo.carga_max_filas_tope', '2000', 'entero', 1, 100000, 'Catálogo de productos',
   'Máximo de filas que una empresa puede configurar para la carga masiva.'),
  ('catalogo.carga_max_mb_default', '2', 'entero', 1, 100, 'Catálogo de productos',
   'Tamaño por defecto (MB) del archivo de carga masiva.'),
  ('catalogo.carga_max_mb_tope', '20', 'entero', 1, 100, 'Catálogo de productos',
   'Tamaño máximo (MB) que una empresa puede configurar para la carga masiva.'),
  ('consulta_ruc.timeout_segundos', '10', 'entero', 1, 60, 'Consulta RUC',
   'Tiempo máximo de espera de cada proveedor de consulta RUC.')
ON CONFLICT (clave) DO NOTHING;

-- ----------------------------------------------------------- catálogos SUNAT
-- catalogo: '03' unidades de medida (UN/ECE rec 20), '07' afectación del IGV.
-- valor: valor interno del sistema (afectaciones); soportado: el sistema sabe
-- calcularlo y generar su XML, solo así puede habilitarse.
CREATE TABLE IF NOT EXISTS catalogo_sunat (
  catalogo        TEXT NOT NULL CHECK (catalogo IN ('03', '07')),
  codigo          TEXT NOT NULL,
  descripcion     TEXT NOT NULL,
  valor           TEXT,
  soportado       BOOLEAN NOT NULL DEFAULT true,
  habilitado      BOOLEAN NOT NULL DEFAULT false,
  oficial         BOOLEAN NOT NULL DEFAULT false,
  orden           INT NOT NULL DEFAULT 0,
  actualizado_en  TIMESTAMPTZ NOT NULL DEFAULT now(),
  actualizado_por TEXT,
  PRIMARY KEY (catalogo, codigo),
  CHECK (soportado OR NOT habilitado)
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_catalogo_sunat_valor
  ON catalogo_sunat (catalogo, valor) WHERE valor IS NOT NULL;

-- Catálogo 03 (subconjunto usual de UN/ECE rec 20). Los 6 de siempre quedan habilitados.
INSERT INTO catalogo_sunat (catalogo, codigo, descripcion, habilitado, oficial, orden) VALUES
  ('03','NIU','Unidad (bienes)', true, true, 1),
  ('03','ZZ','Unidad (servicios)', true, true, 2),
  ('03','KGM','Kilogramo', true, true, 3),
  ('03','LTR','Litro', true, true, 4),
  ('03','MTR','Metro', true, true, 5),
  ('03','BX','Caja', true, true, 6),
  ('03','GRM','Gramo', false, true, 10),
  ('03','TNE','Tonelada métrica', false, true, 11),
  ('03','LBR','Libra', false, true, 12),
  ('03','ONZ','Onza', false, true, 13),
  ('03','MLT','Mililitro', false, true, 14),
  ('03','GLL','Galón (EE. UU.)', false, true, 15),
  ('03','MTQ','Metro cúbico', false, true, 16),
  ('03','MTK','Metro cuadrado', false, true, 17),
  ('03','CMT','Centímetro', false, true, 18),
  ('03','MMT','Milímetro', false, true, 19),
  ('03','KTM','Kilómetro', false, true, 20),
  ('03','INH','Pulgada', false, true, 21),
  ('03','FOT','Pie', false, true, 22),
  ('03','DZN','Docena', false, true, 23),
  ('03','MIL','Millar', false, true, 24),
  ('03','PK','Paquete', false, true, 25),
  ('03','BG','Bolsa', false, true, 26),
  ('03','BO','Botella', false, true, 27),
  ('03','CA','Lata', false, true, 28),
  ('03','SA','Saco', false, true, 29),
  ('03','PR','Par', false, true, 30),
  ('03','SET','Juego', false, true, 31),
  ('03','KT','Kit', false, true, 32),
  ('03','RO','Rollo', false, true, 33),
  ('03','HUR','Hora', false, true, 34),
  ('03','DAY','Día', false, true, 35),
  ('03','MON','Mes', false, true, 36),
  ('03','KWH','Kilovatio hora', false, true, 37)
ON CONFLICT (catalogo, codigo) DO NOTHING;

-- Catálogo 07: solo 10, 20 y 30 están soportados por el cálculo y el XML.
INSERT INTO catalogo_sunat (catalogo, codigo, descripcion, valor, soportado, habilitado, oficial, orden) VALUES
  ('07','10','Gravado - Operación onerosa', 'gravado', true, true, true, 10),
  ('07','11','Gravado - Retiro por premio', NULL, false, false, true, 11),
  ('07','12','Gravado - Retiro por donación', NULL, false, false, true, 12),
  ('07','13','Gravado - Retiro', NULL, false, false, true, 13),
  ('07','14','Gravado - Retiro por publicidad', NULL, false, false, true, 14),
  ('07','15','Gravado - Bonificaciones', NULL, false, false, true, 15),
  ('07','16','Gravado - Retiro por entrega a trabajadores', NULL, false, false, true, 16),
  ('07','17','Gravado - IVAP', NULL, false, false, true, 17),
  ('07','20','Exonerado - Operación onerosa', 'exonerado', true, true, true, 20),
  ('07','21','Exonerado - Transferencia gratuita', NULL, false, false, true, 21),
  ('07','30','Inafecto - Operación onerosa', 'inafecto', true, true, true, 30),
  ('07','31','Inafecto - Retiro por bonificación', NULL, false, false, true, 31),
  ('07','32','Inafecto - Retiro', NULL, false, false, true, 32),
  ('07','33','Inafecto - Retiro por muestras médicas', NULL, false, false, true, 33),
  ('07','34','Inafecto - Retiro por convenio colectivo', NULL, false, false, true, 34),
  ('07','35','Inafecto - Retiro por premio', NULL, false, false, true, 35),
  ('07','36','Inafecto - Retiro por publicidad', NULL, false, false, true, 36),
  ('07','37','Inafecto - Transferencia gratuita', NULL, false, false, true, 37),
  ('07','40','Exportación de bienes o servicios', NULL, false, false, true, 40)
ON CONFLICT (catalogo, codigo) DO NOTHING;

-- ----------------------------------------------------------- cajeros
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema() AND table_name = 'empresas' AND column_name = 'max_cajeros'
  ) THEN
    -- NULL = sin límite. Las empresas existentes reciben el valor por defecto,
    -- o sus cajeros activos actuales si ya tienen más.
    ALTER TABLE empresas ADD COLUMN max_cajeros INT CHECK (max_cajeros IS NULL OR max_cajeros >= 0);
    UPDATE empresas e SET max_cajeros = GREATEST(5, (
      SELECT count(*) FROM usuarios u WHERE u.empresa_id = e.id AND u.rol = 'cajero' AND u.activo));
  END IF;
END $$;

-- Empresa nueva: toma el límite por defecto de los parámetros.
CREATE OR REPLACE FUNCTION empresas_max_cajeros_default() RETURNS trigger AS $$
DECLARE
  def INT;
BEGIN
  IF NEW.max_cajeros IS NULL THEN
    SELECT valor::int INTO def FROM parametros_plataforma WHERE clave = 'empresas.max_cajeros_default';
    IF def IS NOT NULL AND def > 0 THEN
      NEW.max_cajeros := def;
    END IF;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_empresas_max_cajeros ON empresas;
CREATE TRIGGER trg_empresas_max_cajeros BEFORE INSERT ON empresas
  FOR EACH ROW EXECUTE FUNCTION empresas_max_cajeros_default();

-- Ningún camino (alta, edición, reactivación) puede superar el límite.
CREATE OR REPLACE FUNCTION usuarios_limite_cajeros() RETURNS trigger AS $$
DECLARE
  maximo INT;
  activos INT;
BEGIN
  IF NEW.rol <> 'cajero' OR NOT NEW.activo THEN
    RETURN NEW;
  END IF;
  IF TG_OP = 'UPDATE' AND OLD.rol = 'cajero' AND OLD.activo AND OLD.empresa_id = NEW.empresa_id THEN
    RETURN NEW;
  END IF;
  -- Bloquea la empresa para que dos altas simultáneas no pasen el límite.
  SELECT max_cajeros INTO maximo FROM empresas WHERE id = NEW.empresa_id FOR UPDATE;
  IF maximo IS NULL THEN
    RETURN NEW;
  END IF;
  SELECT count(*) INTO activos FROM usuarios
  WHERE empresa_id = NEW.empresa_id AND rol = 'cajero' AND activo AND id <> NEW.id;
  IF activos >= maximo THEN
    RAISE EXCEPTION 'limite_cajeros: la empresa ya tiene % cajeros activos y su plan permite %', activos, maximo
      USING ERRCODE = 'P0001';
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_usuarios_limite_cajeros ON usuarios;
CREATE TRIGGER trg_usuarios_limite_cajeros BEFORE INSERT OR UPDATE ON usuarios
  FOR EACH ROW EXECUTE FUNCTION usuarios_limite_cajeros();
