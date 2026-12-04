"use client";

import { AppNav } from "@/components/shell/AppNav";
import { RequireAuth } from "@/components/shell/RequireAuth";
import { MiCuenta } from "@/components/cuenta/MiCuenta";

/** Mi cuenta: disponible para cajeros y administradores. */
export default function CuentaPage() {
  return (
    <RequireAuth>
      <AppNav />
      <main
        style={{
          display: "block",
          width: "100%",
          minHeight: "calc(100vh - 57px)",
          padding: "var(--spacing-16)",
          maxWidth: "var(--page-max-width)",
          margin: "0 auto",
          textAlign: "left",
        }}
      >
        <MiCuenta />
      </main>
    </RequireAuth>
  );
}
