-- Superadmin como identidad de plataforma separada de los usuarios de tenant.
-- Mueve los superadmins existentes, los saca de usuarios y deja el check de
-- roles de tenant en administrador/cajero/desarrollador.

CREATE TABLE IF NOT EXISTS platform_admins (
  id            TEXT PRIMARY KEY,
  email         TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  nombre        TEXT NOT NULL DEFAULT '',
  activo        BOOLEAN NOT NULL DEFAULT true,
  creado_en     TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO platform_admins (id, email, password_hash, nombre, activo, creado_en)
SELECT id, email, password_hash, nombre, activo, creado_en
FROM usuarios
WHERE rol = 'superadmin'
ON CONFLICT DO NOTHING;

-- api_keys.creado_por referencia usuarios; el superadmin deja de existir allí.
UPDATE api_keys
SET creado_por = NULL
WHERE creado_por IN (SELECT id FROM usuarios WHERE rol = 'superadmin');

DELETE FROM usuarios WHERE rol = 'superadmin';

ALTER TABLE usuarios
  DROP CONSTRAINT IF EXISTS usuarios_rol_check;

ALTER TABLE usuarios
  ADD CONSTRAINT usuarios_rol_check
  CHECK (rol IN ('administrador', 'cajero', 'desarrollador'));
