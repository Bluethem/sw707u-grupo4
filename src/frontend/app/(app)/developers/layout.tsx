"use client";

import type { ReactNode } from "react";
import { RequireRole } from "@/components/shell/RequireRole";

export default function DevelopersLayout({ children }: { children: ReactNode }) {
  return (
    <RequireRole roles={["administrador", "desarrollador", "superadmin"]}>
      {children}
    </RequireRole>
  );
}
