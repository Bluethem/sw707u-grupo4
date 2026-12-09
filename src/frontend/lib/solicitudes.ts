export type EstadoSolicitud = "pendiente" | "aprobada" | "rechazada";

export type Solicitud = {
  id: string;
  ruc: string;
  razon_social: string;
  admin_nombre: string;
  admin_email: string;
  estado: EstadoSolicitud;
  motivo_rechazo?: string;
  revisado_por?: string | null;
  revisado_en?: string | null;
  creado_en: string;
};

export type CredencialesTenant = {
  empresa_id: string;
  ruc: string;
  razon_social: string;
  admin_email: string;
  admin_password: string;
  api_key: string;
  api_key_id: string;
};

export const ESTADO_LABEL: Record<EstadoSolicitud, string> = {
  pendiente: "Pendiente",
  aprobada: "Aprobada",
  rechazada: "Rechazada",
};
