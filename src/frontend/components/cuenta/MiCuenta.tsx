"use client";

import { FormEvent, useState } from "react";
import { Button, Card, Input } from "@/components/ui";
import { ApiError, apiFetch } from "@/lib/api";
import { PASSWORD_MIN, ROL_LABEL, type UsuarioItem } from "@/lib/usuarios";
import { AuthErrorPanel } from "@/components/shell/AuthErrorPanel";
import { useAuth, type MeResponse } from "@/components/shell/AuthProvider";

const tituloStyle: React.CSSProperties = {
  margin: 0,
  fontSize: "var(--text-subheading)",
  fontFamily: "var(--font-family-display)",
  fontWeight: "var(--font-weight-regular)",
};
const seccionStyle: React.CSSProperties = {
  margin: "0 0 var(--spacing-12)",
  fontSize: "var(--text-body)",
  fontWeight: "var(--font-weight-medium)",
};
const ayudaStyle: React.CSSProperties = { margin: 0, fontSize: "13px", color: "var(--color-warm-gray)" };
const formStyle: React.CSSProperties = { display: "flex", flexDirection: "column", gap: "var(--spacing-12)" };
const datoStyle: React.CSSProperties = { display: "flex", flexDirection: "column", gap: "2px" };
const datoLabelStyle: React.CSSProperties = { fontSize: "13px", color: "var(--color-warm-gray)" };

type Aviso = { tipo: "ok" | "error"; texto: string } | null;

function AvisoLinea({ aviso }: { aviso: Aviso }) {
  if (!aviso) return null;
  return (
    <p
      role={aviso.tipo === "error" ? "alert" : "status"}
      style={{
        margin: 0,
        fontSize: "var(--text-body)",
        color: aviso.tipo === "error" ? "var(--color-error-text)" : "var(--color-ink-black)",
      }}
    >
      {aviso.texto}
    </p>
  );
}

function mensaje(err: unknown): string {
  if (!(err instanceof ApiError)) return "No se pudo completar la operación.";
  // La API antepone la categoría ("datos invalidos: ..."); al usuario le basta el motivo.
  const motivo = err.message.replace(/^datos invalidos:\s*/i, "");
  return motivo.charAt(0).toUpperCase() + motivo.slice(1) + (/[.!?]$/.test(motivo) ? "" : ".");
}

export function MiCuenta() {
  const { me, loading, error, refresh, updateUsuario } = useAuth();

  if (loading) return <p style={ayudaStyle}>Cargando…</p>;
  if (!me) {
    if (error && error.status !== 401) {
      return <AuthErrorPanel error={error} onRetry={() => void refresh()} />;
    }
    return null;
  }

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-16)", maxWidth: "640px" }}>
      <div>
        <h1 style={tituloStyle}>Mi cuenta</h1>
        <p style={ayudaStyle}>Tus datos de acceso a FlowFacture.</p>
      </div>
      <DatosPerfil me={me} onNombre={updateUsuario} />
      <CambiarPassword />
    </div>
  );
}

function DatosPerfil({ me, onNombre }: { me: MeResponse; onNombre: (u: UsuarioItem) => void }) {
  const [nombre, setNombre] = useState(me.usuario.nombre);
  const [aviso, setAviso] = useState<Aviso>(null);
  const [guardando, setGuardando] = useState(false);
  const sinCambios = nombre.trim() === me.usuario.nombre;

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (!nombre.trim()) {
      setAviso({ tipo: "error", texto: "El nombre no puede quedar vacío." });
      return;
    }
    setGuardando(true);
    setAviso(null);
    try {
      const usuario = await apiFetch<UsuarioItem>("/api/v1/auth/me", {
        method: "PATCH",
        body: { nombre },
      });
      onNombre(usuario);
      setNombre(usuario.nombre);
      setAviso({ tipo: "ok", texto: "Nombre actualizado." });
    } catch (err) {
      setAviso({ tipo: "error", texto: mensaje(err) });
    } finally {
      setGuardando(false);
    }
  }

  return (
    <Card>
      <h2 style={seccionStyle}>Tus datos</h2>
      <form onSubmit={onSubmit} style={formStyle}>
        <Input label="Nombre" value={nombre} maxLength={120} onChange={(e) => setNombre(e.target.value)} />
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(160px, 1fr))", gap: "var(--spacing-12)" }}>
          <div style={datoStyle}>
            <span style={datoLabelStyle}>Correo</span>
            <span>{me.usuario.email}</span>
          </div>
          <div style={datoStyle}>
            <span style={datoLabelStyle}>Rol</span>
            <span>{ROL_LABEL[me.rol] ?? me.rol}</span>
          </div>
          {me.empresa ? (
            <div style={datoStyle}>
              <span style={datoLabelStyle}>{me.rol === "desarrollador" ? "Organización" : "Empresa"}</span>
              <span>
                {me.empresa.razon_social}
                {me.rol === "desarrollador" ? "" : ` · RUC ${me.empresa.ruc}`}
              </span>
            </div>
          ) : (
            <div style={datoStyle}>
              <span style={datoLabelStyle}>Cuenta</span>
              <span>Plataforma</span>
            </div>
          )}
        </div>
        <p style={ayudaStyle}>
          {me.rol === "administrador"
            ? "Tu correo se cambia desde Usuarios. Tu propio rol no lo puedes cambiar: debe hacerlo otro administrador."
            : me.rol === "desarrollador"
              ? "Tu usuario pertenece a esta organización. Las API keys emiten con el RUC y las credenciales SUNAT de la empresa, no con datos personales."
              : me.rol === "superadmin"
                ? "Cuenta de plataforma: no pertenece a una empresa. Administra tenants, usuarios y solicitudes desde el menú Plataforma."
                : "El correo y el rol solo los puede cambiar un administrador."}
        </p>
        <AvisoLinea aviso={aviso} />
        <div>
          <Button type="submit" disabled={guardando || sinCambios}>
            {guardando ? "Guardando…" : "Guardar nombre"}
          </Button>
        </div>
      </form>
    </Card>
  );
}

function CambiarPassword() {
  const [actual, setActual] = useState("");
  const [nueva, setNueva] = useState("");
  const [confirmacion, setConfirmacion] = useState("");
  const [mostrar, setMostrar] = useState(false);
  const [aviso, setAviso] = useState<Aviso>(null);
  const [guardando, setGuardando] = useState(false);

  const errorNueva =
    nueva && nueva.length < PASSWORD_MIN
      ? `Debe tener al menos ${PASSWORD_MIN} caracteres.`
      : nueva && nueva === actual
        ? "Debe ser distinta de la actual."
        : undefined;
  const errorConfirmacion = confirmacion && confirmacion !== nueva ? "No coincide con la nueva contraseña." : undefined;
  const listo = actual && nueva && confirmacion && !errorNueva && !errorConfirmacion;

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (!listo) return;
    setGuardando(true);
    setAviso(null);
    try {
      const res = await apiFetch<{ sesiones_cerradas: number }>("/api/v1/auth/password", {
        method: "POST",
        body: { password_actual: actual, password_nueva: nueva },
      });
      setActual("");
      setNueva("");
      setConfirmacion("");
      const n = res.sesiones_cerradas;
      setAviso({
        tipo: "ok",
        texto:
          n > 0
            ? `Contraseña actualizada. Se cerró la sesión en ${n} ${n === 1 ? "otro equipo" : "otros equipos"}.`
            : "Contraseña actualizada.",
      });
    } catch (err) {
      setAviso({ tipo: "error", texto: mensaje(err) });
    } finally {
      setGuardando(false);
    }
  }

  const tipo = mostrar ? "text" : "password";
  return (
    <Card>
      <h2 style={seccionStyle}>Cambiar contraseña</h2>
      <form onSubmit={onSubmit} style={formStyle}>
        <Input
          label="Contraseña actual"
          type={tipo}
          autoComplete="current-password"
          value={actual}
          onChange={(e) => setActual(e.target.value)}
        />
        <Input
          label="Nueva contraseña"
          type={tipo}
          autoComplete="new-password"
          value={nueva}
          error={errorNueva}
          onChange={(e) => setNueva(e.target.value)}
        />
        <Input
          label="Repite la nueva contraseña"
          type={tipo}
          autoComplete="new-password"
          value={confirmacion}
          error={errorConfirmacion}
          onChange={(e) => setConfirmacion(e.target.value)}
        />
        <label style={{ display: "flex", alignItems: "center", gap: "var(--spacing-8)", fontSize: "var(--text-body)" }}>
          <input type="checkbox" checked={mostrar} onChange={(e) => setMostrar(e.target.checked)} />
          Mostrar contraseñas
        </label>
        <p style={ayudaStyle}>
          Al cambiarla se cierran tus sesiones abiertas en otros equipos; esta sigue activa.
        </p>
        <AvisoLinea aviso={aviso} />
        <div>
          <Button type="submit" disabled={!listo || guardando}>
            {guardando ? "Cambiando…" : "Cambiar contraseña"}
          </Button>
        </div>
      </form>
    </Card>
  );
}
