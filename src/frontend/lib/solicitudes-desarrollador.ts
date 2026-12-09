export type EstadoSolicitudDesarrollador = "pendiente" | "aprobada" | "rechazada";

export type SolicitudDesarrollador = {
  id: string;
  empresa_id: string;
  empresa_nombre: string;
  empresa_ruc: string;
  nombre: string;
  email: string;
  estado: EstadoSolicitudDesarrollador;
  motivo_rechazo?: string;
  revisado_por?: string | null;
  revisado_en?: string | null;
  creado_en: string;
};

export type AprobacionDesarrollador = {
  solicitud: SolicitudDesarrollador;
  usuario: {
    id: string;
    empresa_id: string;
    email: string;
    nombre: string;
    rol: string;
    activo: boolean;
    creado_en: string;
  };
  password_temporal: string;
};

export const ESTADO_DESARROLLADOR_LABEL: Record<EstadoSolicitudDesarrollador, string> = {
  pendiente: "Pendiente",
  aprobada: "Aprobada",
  rechazada: "Rechazada",
};
