import { apiFetch } from "./api";

export type SunatEstado = {
  configurado: boolean;
  ruc?: string;
  sol_user?: string;
  env?: string;
  min_interval_seconds?: number;
  max_envios_dia?: number;
  activo: boolean;
  certificado_cargado: boolean;
  actualizado_en?: string;
};

export type SunatGuardarInput = {
  ruc?: string;
  sol_user?: string;
  sol_password?: string;
  cert_pfx_base64?: string;
  cert_password?: string;
  env?: string;
  min_interval_seconds?: number;
  max_envios_dia?: number;
  activo?: boolean;
};

export function getSunat(): Promise<SunatEstado> {
  return apiFetch<SunatEstado>("/api/v1/empresas/me/sunat");
}

export function saveSunat(input: SunatGuardarInput): Promise<SunatEstado> {
  return apiFetch<SunatEstado>("/api/v1/empresas/me/sunat", {
    method: "PUT",
    body: input,
  });
}

export function deleteSunat(): Promise<void> {
  return apiFetch<void>("/api/v1/empresas/me/sunat", { method: "DELETE" });
}
