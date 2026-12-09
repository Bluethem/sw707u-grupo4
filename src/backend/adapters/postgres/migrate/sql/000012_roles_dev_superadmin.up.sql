-- Portal de desarrolladores: roles de plataforma.
-- El runner re-ejecuta todas las migraciones en cada arranque, así que el
-- constraint se reemplaza con el patrón DROP IF EXISTS + ADD.

ALTER TABLE usuarios
  DROP CONSTRAINT IF EXISTS usuarios_rol_check;

ALTER TABLE usuarios
  ADD CONSTRAINT usuarios_rol_check
  CHECK (rol IN ('administrador', 'cajero', 'desarrollador', 'superadmin'));
