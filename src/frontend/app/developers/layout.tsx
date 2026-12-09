"use client";

import type { ReactNode } from "react";
import { DevelopersShell } from "@/components/developers/DevelopersShell";
import { RequireRole } from "@/components/shell/RequireRole";

export default function DevelopersLayout({ children }: { children: ReactNode }) {
  return (
    <RequireRole roles={["desarrollador", "superadmin"]}>
      <DevelopersShell>{children}</DevelopersShell>
    </RequireRole>
  );
}
