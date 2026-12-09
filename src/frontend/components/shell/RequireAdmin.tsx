"use client";

import type { ReactNode } from "react";
import { RequireRole } from "./RequireRole";

/** Operación de la propia empresa: solo administrador. */
export function RequireAdmin({ children }: { children: ReactNode }) {
  return <RequireRole roles={["administrador"]}>{children}</RequireRole>;
}
