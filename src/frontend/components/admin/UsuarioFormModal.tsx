"use client";

import { FormEvent, useEffect, useState } from "react";
import { Button, Input } from "@/components/ui";
import { ApiError, apiFetch } from "@/lib/api";
import {
  PASSWORD_MIN,
  ROL_LABEL,
  generarPasswordTemporal,
  type RolUsuario,
  type UsuarioItem,
} from "@/lib/usuarios";
import { ModalShell } from "./ModalShell";
import { selectFieldStyle } from "./table-styles";

export type UsuarioModalMode = "create" | "edit" | "password";

type Props = {
  open: boolean;
  mode: UsuarioModalMode;
  usuario: UsuarioItem | null;
  esUnoMismo: boolean;
  rolesPermitidos: RolUsuario[];
  onClose: () => void;
  /** Recibe la contraseña temporal cuando se creó un usuario o se restableció. */
  onSaved: (resultado: { usuario: UsuarioItem; passwordTemporal?: string }) => void;
};

const labelStyle: React.CSSProperties = { display: "flex", flexDirection: "column", gap: "var(--spacing-4)" };
const labelTextStyle: React.CSSProperties = {
  fontSize: "var(--text-body)",
  color: "var(--color-warm-gray)",
  fontWeight: "var(--font-weight-medium)",
};
const ayudaStyle: React.CSSProperties = { margin: 0, fontSize: "13px", color: "var(--color-warm-gray)" };

const TITULOS: Record<UsuarioModalMode, string> = {
  create: "Nuevo usuario",
  edit: "Editar usuario",
  password: "Restablecer contraseña",
};

export function UsuarioFormModal({ open, mode, usuario, esUnoMismo, rolesPermitidos, onClose, onSaved }: Props) {
  const [nombre, setNombre] = useState("");
  const [email, setEmail] = useState("");
  const [rol, setRol] = useState<RolUsuario>("cajero");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | undefined>();
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!open) return;
    setError(undefined);
    setSubmitting(false);
    setNombre(usuario?.nombre ?? "");
    setEmail(usuario?.email ?? "");
    setRol(usuario?.rol ?? "cajero");
    setPassword(mode === "edit" ? "" : generarPasswordTemporal());
  }, [open, mode, usuario]);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(undefined);
    if (mode !== "password" && !email.trim()) {
      setError("Indica el correo del usuario.");
      return;
    }
    if (mode !== "edit" && password.length < PASSWORD_MIN) {
      setError(`La contraseña debe tener al menos ${PASSWORD_MIN} caracteres.`);
      return;
    }
    setSubmitting(true);
    try {
      if (mode === "create") {
        const creado = await apiFetch<UsuarioItem>("/api/v1/usuarios", {
          method: "POST",
          body: { nombre: nombre.trim(), email: email.trim(), rol, password },
        });
        onSaved({ usuario: creado, passwordTemporal: password });
      } else if (usuario) {
        const body: Record<string, unknown> = { id: usuario.id };
        if (mode === "password") {
          body.password = password;
        } else {
          body.nombre = nombre.trim();
          body.email = email.trim();
          body.rol = rol;
        }
        const actualizado = await apiFetch<UsuarioItem>("/api/v1/usuarios", { method: "PATCH", body });
        onSaved({ usuario: actualizado, passwordTemporal: mode === "password" ? password : undefined });
      }
      onClose();
    } catch (err) {
      setError(err instanceof ApiError ? mensajeError(err) : "No se pudo guardar.");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <ModalShell open={open} title={TITULOS[mode]} onClose={onClose}>
      <form
        onSubmit={(ev) => void onSubmit(ev)}
        style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-12)" }}
      >
        {mode === "password" ? (
          <p style={{ margin: 0, fontSize: "var(--text-body)" }}>
            {usuario?.nombre || usuario?.email} recibirá una contraseña temporal nueva. La anterior deja de
            funcionar en cuanto guardes.
          </p>
        ) : (
          <>
            <Input label="Nombre" value={nombre} onChange={(ev) => setNombre(ev.target.value)} autoComplete="off" />
            <Input
              label="Correo"
              type="email"
              value={email}
              onChange={(ev) => setEmail(ev.target.value)}
              autoComplete="off"
              required
            />
            <label style={labelStyle}>
              <span style={labelTextStyle}>Rol</span>
              <select
                value={rol}
                onChange={(ev) => setRol(ev.target.value as RolUsuario)}
                style={selectFieldStyle}
                disabled={mode === "edit" && esUnoMismo}
              >
                {(rolesPermitidos.map((r) => (
                  <option key={r} value={r}>
                    {ROL_LABEL[r]}
                  </option>
                )))}
              </select>
              <p style={ayudaStyle}>
                {mode === "edit" && esUnoMismo
                  ? "No puedes cambiar tu propio rol."
                  : rol === "administrador"
                    ? "Acceso completo: catálogo, series, usuarios, bajas y reportes."
                    : rol === "desarrollador"
                      ? "Miembro interno de esta empresa: administra API keys y consumo; emite con el RUC de la organización."
                      : rol === "superadmin"
                        ? "Plataforma completa y operación de su propia empresa."
                        : "Vende en caja, emite comprobantes y consulta."}
              </p>
            </label>
          </>
        )}

        {mode !== "edit" ? (
          <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)" }}>
            <div style={{ display: "flex", gap: "var(--spacing-8)", alignItems: "flex-end" }}>
              <div style={{ flex: 1 }}>
                <Input
                  label="Contraseña temporal"
                  value={password}
                  onChange={(ev) => setPassword(ev.target.value)}
                  autoComplete="new-password"
                  style={{ fontFamily: "var(--font-family-mono, monospace)" }}
                />
              </div>
              <Button type="button" variant="ghost" onClick={() => setPassword(generarPasswordTemporal())}>
                Generar
              </Button>
            </div>
            <p style={ayudaStyle}>Entrégasela al usuario; podrá cambiarla desde «Mi cuenta».</p>
          </div>
        ) : null}

        {error ? (
          <p role="alert" style={{ margin: 0, color: "var(--color-error-text)", fontSize: "var(--text-body)" }}>
            {error}
          </p>
        ) : null}
        <div style={{ display: "flex", justifyContent: "flex-end", gap: "var(--spacing-8)" }}>
          <Button type="button" variant="ghost" onClick={onClose} disabled={submitting}>
            Cancelar
          </Button>
          <Button type="submit" disabled={submitting}>
            {submitting ? "Guardando…" : mode === "create" ? "Crear usuario" : "Guardar"}
          </Button>
        </div>
      </form>
    </ModalShell>
  );
}

export function mensajeError(err: ApiError): string {
  if (err.status === 409 && err.message === "recurso duplicado") {
    return "Ya existe un usuario con ese correo.";
  }
  return err.message;
}
