"use client";

import { Button, Card } from "@/components/ui";
import type { AuthError } from "./AuthProvider";

type Props = {
  error: AuthError;
  onRetry: () => void;
};

export function AuthErrorPanel({ error, onRetry }: Props) {
  const esLimite = error.status === 429;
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
      <Card style={{ width: "100%", maxWidth: 460 }}>
        <h1
          style={{
            margin: "0 0 var(--spacing-8)",
            fontSize: "var(--text-subheading)",
            fontFamily: "var(--font-family-display)",
            fontWeight: "var(--font-weight-regular)",
          }}
        >
          {esLimite ? "Demasiadas solicitudes" : "No se pudo cargar tu sesión"}
        </h1>
        <p style={{ margin: "0 0 var(--spacing-16)", color: "var(--color-warm-gray)" }}>
          {esLimite
            ? `El servidor limitó las peticiones${error.retryAfterSeconds ? `; reintenta en ${error.retryAfterSeconds} s` : ""}.`
            : error.message}
        </p>
        <Button type="button" onClick={onRetry}>
          Reintentar
        </Button>
      </Card>
    </main>
  );
}
