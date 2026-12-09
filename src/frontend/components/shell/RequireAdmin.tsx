"use client";

import type { ReactNode } from "react";
import { RequireRole } from "./RequireRole";

/** Operación de la propia empresa: administrador o superadmin. */
export function RequireAdmin({ children }: { children: ReactNode }) {
  return <RequireRole roles={["administrador", "superadmin"]}>{children}</RequireRole>;
}
