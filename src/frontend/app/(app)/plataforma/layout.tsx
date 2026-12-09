"use client";

import type { ReactNode } from "react";
import { RequireRole } from "@/components/shell/RequireRole";

export default function PlataformaLayout({ children }: { children: ReactNode }) {
  return <RequireRole roles={["superadmin"]}>{children}</RequireRole>;
}
