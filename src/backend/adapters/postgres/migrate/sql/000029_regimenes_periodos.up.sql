-- Régimen tributario por empresa, cronograma de vencimientos y periodos
-- tributarios (apoyo a la declaración mensual). Idempotente: el runner repite
-- las migraciones y no debe pisar lo que el superadmin cambie después.

-- ----------------------------------------------------------- regímenes
-- Los códigos son fijos (el sistema decide reglas con ellos); el superadmin
-- mantiene nombres, tasas, topes y si están habilitados.
CREATE TABLE IF NOT EXISTS regimenes_tributarios (
  codigo             TEXT PRIMARY KEY CHECK (codigo IN ('rus', 'especial', 'mype', 'general')),
  nombre             TEXT NOT NULL,
  descripcion        TEXT NOT NULL DEFAULT '',
  permite_factura    BOOLEAN NOT NULL DEFAULT true,
  declara_igv        BOOLEAN NOT NULL DEFAULT true,
  -- Pago a cuenta mensual de renta sobre los ingresos netos (0.015 = 1,5 %).
  tasa_renta         NUMERIC(7,5) CHECK (tasa_renta IS NULL OR (tasa_renta >= 0 AND tasa_renta < 1)),
  -- MYPE Tributario: tasa cuando los ingresos del año superan tope_uit_anual.
  tasa_renta_exceso  NUMERIC(7,5) CHECK (tasa_renta_exceso IS NULL OR (tasa_renta_exceso >= 0 AND tasa_renta_exceso < 1)),
  tope_uit_anual     NUMERIC(10,2) CHECK (tope_uit_anual IS NULL OR tope_uit_anual > 0),
  -- Nuevo RUS: cuota fija por categoría según ingresos del mes.
  cuota1             NUMERIC(10,2),
  tope1              NUMERIC(14,2),
  cuota2             NUMERIC(10,2),
  tope2              NUMERIC(14,2),
  habilitado         BOOLEAN NOT NULL DEFAULT true,
  orden              INT NOT NULL DEFAULT 0,
  actualizado_en     TIMESTAMPTZ NOT NULL DEFAULT now(),
  actualizado_por    TEXT
);

INSERT INTO regimenes_tributarios
  (codigo, nombre, descripcion, permite_factura, declara_igv, tasa_renta, tasa_renta_exceso, tope_uit_anual, cuota1, tope1, cuota2, tope2, orden)
VALUES
  ('rus', 'Nuevo RUS',
   'Personas naturales con negocio pequeño. Pagan una cuota fija mensual que reemplaza al IGV y a la renta. Solo emiten boletas.',
   false, false, NULL, NULL, NULL, 20, 5000, 50, 8000, 1),
  ('especial', 'Régimen Especial de Renta (RER)',
   'Pago mensual de renta del 1,5 % de los ingresos netos y declaración mensual del IGV. Sin declaración anual de renta.',
   true, true, 0.015, NULL, NULL, NULL, NULL, NULL, NULL, 2),
  ('mype', 'Régimen MYPE Tributario',
   'Pago a cuenta mensual del 1 % de los ingresos netos hasta 300 UIT al año; por encima, 1,5 % o el coeficiente. Declara IGV mensual y renta anual.',
   true, true, 0.01, 0.015, 300, NULL, NULL, NULL, NULL, 3),
  ('general', 'Régimen General',
   'Pago a cuenta mensual del 1,5 % de los ingresos netos (o el coeficiente del año anterior). Declara IGV mensual y renta anual.',
   true, true, 0.015, NULL, NULL, NULL, NULL, NULL, NULL, 4)
ON CONFLICT (codigo) DO NOTHING;

-- Empresas con un régimen desconocido quedan sin régimen (las reglas lo piden).
UPDATE empresas SET regimen = '' WHERE regimen <> '' AND regimen NOT IN ('rus', 'especial', 'mype', 'general');

ALTER TABLE solicitudes_acceso ADD COLUMN IF NOT EXISTS regimen TEXT NOT NULL DEFAULT '';

-- ----------------------------------------------------------- cronograma
-- Fecha de vencimiento de la declaración mensual de cada periodo según el
-- último dígito del RUC. La publica SUNAT cada año; la carga el superadmin.
CREATE TABLE IF NOT EXISTS cronograma_vencimientos (
  periodo         TEXT NOT NULL CHECK (periodo ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
  digito          SMALLINT NOT NULL CHECK (digito BETWEEN 0 AND 9),
  vence           DATE NOT NULL,
  actualizado_en  TIMESTAMPTZ NOT NULL DEFAULT now(),
  actualizado_por TEXT,
  PRIMARY KEY (periodo, digito)
);

-- ----------------------------------------------------------- periodos
CREATE TABLE IF NOT EXISTS periodos_tributarios (
  empresa_id      TEXT NOT NULL REFERENCES empresas(id),
  periodo         TEXT NOT NULL CHECK (periodo ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
  igv_compras     NUMERIC(18,2) CHECK (igv_compras IS NULL OR igv_compras >= 0),
  notas           TEXT NOT NULL DEFAULT '',
  cerrado         BOOLEAN NOT NULL DEFAULT false,
  cerrado_en      TIMESTAMPTZ,
  cerrado_por     TEXT,
  actualizado_en  TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (empresa_id, periodo)
);

-- ----------------------------------------------------------- parámetros
INSERT INTO parametros_plataforma (clave, valor, tipo, minimo, maximo, grupo, descripcion) VALUES
  ('tributario.uit', '5500', 'decimal', 1000, 100000, 'Tributario',
   'Valor de la UIT vigente (soles). Se usa para el tope de 300 UIT del Régimen MYPE Tributario.'),
  ('tributario.uit_anio', '2026', 'entero', 2020, 2100, 'Tributario',
   'Año al que corresponde la UIT registrada. Si no es el año actual, aparece una tarea para actualizarla.')
ON CONFLICT (clave) DO NOTHING;
