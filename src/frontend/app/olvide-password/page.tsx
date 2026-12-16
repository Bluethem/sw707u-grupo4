"use client";

import Link from "next/link";
import { FormEvent, useState } from "react";
import { Button, Input } from "@/components/ui";
import { PaginaPublica } from "@/components/shell/PaginaPublica";
import { ApiError, apiFetch } from "@/lib/api";

const columna: React.CSSProperties = { display: "flex", flexDirection: "column", gap: "var(--spacing-12)" };

export default function OlvidePasswordPage() {
  const [email, setEmail] = useState("");
  const [enviando, setEnviando] = useState(false);
  const [mensaje, setMensaje] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setEnviando(true);
    setError(null);
    try {
      const res = await apiFetch<{ mensaje: string }>("/api/v1/publico/password/olvide", {
        method: "POST",
        token: null,
        body: { email: email.trim() },
      });
      setMensaje(res.mensaje);
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 429
          ? "Demasiados intentos. Espera un minuto e inténtalo de nuevo."
          : err instanceof ApiError
            ? err.message
            : "No se pudo enviar el pedido.",
      );
    } finally {
      setEnviando(false);
    }
  }

  return (
    <PaginaPublica titulo="Recupera tu" resaltado="contraseña">
      {mensaje ? (
        <div style={columna}>
          <p role="status" style={{ margin: 0 }}>
            {mensaje}
          </p>
          <p style={{ margin: 0, fontSize: "13px", color: "var(--color-warm-gray)" }}>
            El enlace vence en 30 minutos y solo sirve una vez.
          </p>
          <Link href="/login" style={{ color: "var(--color-cyan-edge)" }}>
            Volver al inicio de sesión
          </Link>
        </div>
      ) : (
        <form onSubmit={onSubmit} style={columna}>
          <p style={{ margin: 0 }}>Escribe el correo con el que entras a FlowFacture y te enviaremos un enlace.</p>
          <Input
            label="Correo"
            type="email"
            autoComplete="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
          />
          {error ? (
            <p role="alert" style={{ margin: 0, color: "var(--color-error-text)" }}>
              {error}
            </p>
          ) : null}
          <Button type="submit" disabled={enviando || !email.trim()} style={{ width: "100%" }}>
            {enviando ? "Enviando…" : "Enviar enlace"}
          </Button>
          <Link href="/login" style={{ color: "var(--color-cyan-edge)", fontSize: "13px", textAlign: "center" }}>
            Volver al inicio de sesión
          </Link>
        </form>
      )}
    </PaginaPublica>
  );
}
