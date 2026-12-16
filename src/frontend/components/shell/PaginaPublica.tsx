import type { ReactNode } from "react";
import { Card } from "@/components/ui";

/** Marco de las páginas sin sesión (recuperar contraseña, confirmar correo). */
export function PaginaPublica({ titulo, resaltado, children }: { titulo: string; resaltado: string; children: ReactNode }) {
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
        <p
          style={{
            margin: 0,
            fontSize: "13px",
            color: "var(--color-warm-gray)",
            textTransform: "uppercase",
            letterSpacing: "0.08em",
          }}
        >
          FlowFacture
        </p>
        <h1
          style={{
            margin: "var(--spacing-4) 0 var(--spacing-12)",
            fontSize: "var(--text-heading-sm)",
            lineHeight: "var(--leading-heading-sm)",
            fontFamily: "var(--font-family-display)",
            fontWeight: "var(--font-weight-regular)",
          }}
        >
          {titulo} <span className="highlight-span">{resaltado}</span>
        </h1>
        {children}
      </Card>
    </main>
  );
}
