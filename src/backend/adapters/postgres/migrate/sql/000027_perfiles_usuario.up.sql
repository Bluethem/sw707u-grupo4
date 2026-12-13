-- Perfil personal de cada persona que inicia sesión (usuarios de empresa y
-- superadmins): foto pequeña y preferencias de la interfaz.
CREATE TABLE IF NOT EXISTS perfiles_usuario (
  usuario_id     TEXT PRIMARY KEY,
  avatar         TEXT,
  preferencias   JSONB NOT NULL DEFAULT '{}'::jsonb,
  actualizado_en TIMESTAMPTZ NOT NULL DEFAULT now()
);
