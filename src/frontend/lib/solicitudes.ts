export type EstadoSolicitud = "pendiente" | "aprobada" | "rechazada";

export type Solicitud = {
  /** Régimen declarado por la empresa al registrarse (vacío si no lo indicó). */
  regimen?: string;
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
  email_verificado_en?: string | null;
  consentimiento_en?: string | null;
  politica_version?: string;
  ruc_verificacion?: VerificacionRUC | null;
};

export type VerificacionRUC = {
  fuente: string; // padron_sunat, apiperu, factiliza, zodipe, demo, manual, no_configurada
  encontrado: boolean;
  razon_social?: string;
  estado?: string;
  condicion?: string;
  direccion?: string;
  tipo_contribuyente?: string;
  actividades?: string[];
  categoria?: string;
  verificado_por?: string;
  nota?: string;
  coincide_razon_social: boolean;
  persona_natural: boolean;
  consultado_en: string;
  padron_fecha?: string;
};

export type CredencialesTenant = {
  empresa_id: string;
  ruc: string;
  razon_social: string;
  admin_email: string;
  admin_password: string;
};

export const ESTADO_LABEL: Record<EstadoSolicitud, string> = {
  pendiente: "Pendiente",
  aprobada: "Aprobada",
  rechazada: "Rechazada",
};
