"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";
import { AppNav } from "@/components/shell/AppNav";

const ENLACES = [
  { href: "/developers/api-keys", label: "API Keys" },
  { href: "/developers/usage", label: "Consumo" },
];

export function DevelopersShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();

  return (
    <>
      <AppNav />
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
            position: "sticky",
            top: 0,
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
            Desarrollo
          </p>
          <nav style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)" }}>
            {ENLACES.map((enlace) => {
              const activo = pathname === enlace.href || pathname.startsWith(`${enlace.href}/`);
              return (
                <Link
                  key={enlace.href}
                  href={enlace.href}
                  style={{
                    padding: "8px 12px",
                    borderRadius: "var(--radius-inputs)",
                    textDecoration: "none",
                    fontSize: "var(--text-body)",
                    color: activo ? "var(--color-ink-black)" : "var(--color-warm-gray)",
                    background: activo ? "var(--color-sky-wash)" : "transparent",
                    fontWeight: activo ? "var(--font-weight-medium)" : "var(--font-weight-regular)",
                  }}
                >
                  {enlace.label}
                </Link>
              );
            })}
          </nav>
        </aside>

        <main
          style={{
            flex: 1,
            minWidth: 0,
            padding: "var(--spacing-24)",
            textAlign: "left",
          }}
        >
          {children}
        </main>
      </div>
    </>
  );
}
