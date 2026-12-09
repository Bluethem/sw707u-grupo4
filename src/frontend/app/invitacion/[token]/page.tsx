"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { FormEvent, useEffect, useState } from "react";
import { Button, Card, Input } from "@/components/ui";
import { ApiError, apiFetch } from "@/lib/api";

type Invitacion = {
  email: string;
  nombre: string;
  empresa: string;
  rol: string;
  expira_en: string;
};

const ayuda: React.CSSProperties = { margin: 0, fontSize: "13px", color: "var(--color-warm-gray)" };

export default function InvitacionPage() {
  const params = useParams();
  const token = typeof params.token === "string" ? params.token : "";
  const [inv, setInv] = useState<Invitacion | null>(null);
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState<string | undefined>();
  const [password, setPassword] = useState("");
  const [confirmacion, setConfirmacion] = useState("");
  const [enviando, setEnviando] = useState(false);
  const [listo, setListo] = useState(false);

  useEffect(() => {
    let cancelled = false;
    apiFetch<Invitacion>(`/api/v1/invitaciones/${encodeURIComponent(token)}`, { token: null })
      .then((data) => {
        if (!cancelled) setInv(data);
      })
      .catch((e) => {
        if (!cancelled) {
          setError(e instanceof ApiError ? e.message : "Invitación inválida o vencida");
        }
      })
      .finally(() => {
        if (!cancelled) setCargando(false);
      });
    return () => {
      cancelled = true;
    };
  }, [token]);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(undefined);
    if (password.length < 8) {
      setError("La contraseña debe tener al menos 8 caracteres.");
      return;
    }
    if (password !== confirmacion) {
      setError("Las contraseñas no coinciden.");
      return;
    }
    setEnviando(true);
    try {
      await apiFetch(`/api/v1/invitaciones/${encodeURIComponent(token)}`, {
        method: "POST",
        token: null,
        body: { password },
      });
      setListo(true);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "No se pudo crear la contraseña");
    } finally {
      setEnviando(false);
    }
  }

  return (
    <main
      style={{
        minHeight: "100vh",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        padding: "var(--spacing-24)",
      }}
    >
      <Card style={{ width: "100%", maxWidth: 480 }}>
        <p style={{ ...ayuda, textTransform: "uppercase", letterSpacing: "0.08em" }}>FlowFacture</p>
        <h1
          style={{
            margin: "var(--spacing-4) 0 var(--spacing-8)",
            fontSize: "var(--text-heading-sm)",
            lineHeight: "var(--leading-heading-sm)",
            fontFamily: "var(--font-family-display)",
            fontWeight: "var(--font-weight-regular)",
          }}
        >
          Activa tu <span className="highlight-span">acceso</span>
        </h1>

        {cargando ? (
          <p style={ayuda}>Cargando invitación…</p>
        ) : listo ? (
          <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-12)" }}>
            <p role="status" style={{ margin: 0 }}>
              Contraseña creada correctamente. Ya puedes iniciar sesión.
            </p>
            <Link href="/login" style={{ color: "var(--color-cyan-edge)" }}>
              Ir a iniciar sesión
            </Link>
          </div>
        ) : !inv ? (
          <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-12)" }}>
            <p role="alert" style={{ margin: 0, color: "var(--color-error-text)" }}>
              {error ?? "Invitación inválida o vencida."}
            </p>
            <Link href="/login" style={{ color: "var(--color-cyan-edge)" }}>
              Volver al inicio de sesión
            </Link>
          </div>
        ) : (
          <form onSubmit={(e) => void onSubmit(e)} style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-12)" }}>
            <p style={{ margin: 0 }}>
              Te invitamos a <strong>{inv.empresa}</strong> como <strong>{inv.rol}</strong>.
            </p>
            <p style={ayuda}>Cuenta: {inv.email}</p>
            <Input
              label="Contraseña"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="new-password"
              required
            />
            <Input
              label="Confirmar contraseña"
              type="password"
              value={confirmacion}
              onChange={(e) => setConfirmacion(e.target.value)}
              autoComplete="new-password"
              required
            />
            <p style={ayuda}>Mínimo 8 caracteres.</p>
            {error ? (
              <p role="alert" style={{ margin: 0, color: "var(--color-error-text)" }}>
                {error}
              </p>
            ) : null}
            <Button type="submit" disabled={enviando}>
              {enviando ? "Guardando…" : "Crear contraseña"}
            </Button>
          </form>
        )}
      </Card>
    </main>
  );
}
