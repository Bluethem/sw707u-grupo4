-- Verificación por correo de la contraseña: código de 6 dígitos para
-- confirmar un cambio y enlace de un solo uso para recuperar la cuenta.
-- Solo se guarda el hash del código o del enlace.
CREATE TABLE IF NOT EXISTS password_verificaciones (
    id                  TEXT PRIMARY KEY,
    tipo                TEXT NOT NULL CHECK (tipo IN ('cambio', 'recuperacion')),
    cuenta              TEXT NOT NULL CHECK (cuenta IN ('usuario', 'plataforma')),
    cuenta_id           TEXT NOT NULL,
    empresa_id          TEXT NOT NULL DEFAULT '',
    email               TEXT NOT NULL,
    secreto_hash        TEXT NOT NULL,
    password_hash_nueva TEXT NOT NULL DEFAULT '',
    intentos            INT NOT NULL DEFAULT 0,
    ip                  TEXT NOT NULL DEFAULT '',
    expira_en           TIMESTAMPTZ NOT NULL,
    usado_en            TIMESTAMPTZ,
    creado_en           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_password_verif_secreto ON password_verificaciones (secreto_hash);
CREATE INDEX IF NOT EXISTS idx_password_verif_cuenta ON password_verificaciones (cuenta_id, tipo, creado_en DESC);
CREATE INDEX IF NOT EXISTS idx_password_verif_email ON password_verificaciones (email, tipo, creado_en DESC);
