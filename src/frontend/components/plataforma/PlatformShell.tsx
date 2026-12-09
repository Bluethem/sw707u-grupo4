"use client";

import type { ReactNode } from "react";

export function PlatformShell({ children }: { children: ReactNode }) {
  return (
    <>
      <div
        style={{
          display: "flex",
          alignItems: "flex-start",
          width: "100%",
          maxWidth: "var(--page-max-width)",
          margin: "0 auto",
          minHeight: "calc(100vh - 57px)",
        }}
      >
        <aside
          style={{
            width: "220px",
            flex: "0 0 220px",
            padding: "var(--spacing-24) var(--spacing-16)",
            borderRight: "1px solid var(--color-stone-border)",
          }}
        >
          <p
            style={{
              margin: "0 0 var(--spacing-12)",
              fontSize: "12px",
              fontWeight: "var(--font-weight-medium)",
              color: "var(--color-warm-gray)",
              textTransform: "uppercase",
              letterSpacing: "0.06em",
            }}
          >
            Plataforma
          </p>
          <span
            style={{
              display: "block",
              padding: "8px 12px",
              borderRadius: "var(--radius-inputs)",
              fontSize: "var(--text-body)",
              color: "var(--color-ink-black)",
              background: "var(--color-sky-wash)",
              fontWeight: "var(--font-weight-medium)",
            }}
          >
            Solicitudes
          </span>
        </aside>

        <main style={{ flex: 1, minWidth: 0, padding: "var(--spacing-24)", textAlign: "left" }}>{children}</main>
      </div>
    </>
  );
}
