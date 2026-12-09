"use client";

import type { ReactNode } from "react";
import { PlatformShell } from "@/components/plataforma/PlatformShell";
import { AppNav } from "@/components/shell/AppNav";
import { RequireRole } from "@/components/shell/RequireRole";

export default function PlataformaLayout({ children }: { children: ReactNode }) {
  return (
    <RequireRole roles={["superadmin"]}>
      <AppNav />
      <PlatformShell>{children}</PlatformShell>
    </RequireRole>
  );
}
