export type WebhookEvento =
  | "comprobante.aceptado"
  | "comprobante.rechazado"
  | "comprobante.observado"
  | "comprobante.anulado";

export const WEBHOOK_EVENTOS: { value: WebhookEvento; label: string; description: string }[] = [
  { value: "comprobante.aceptado", label: "Aceptado", description: "SUNAT aceptó el comprobante." },
  { value: "comprobante.rechazado", label: "Rechazado", description: "SUNAT rechazó el comprobante." },
  { value: "comprobante.observado", label: "Observado", description: "SUNAT lo aceptó con observaciones." },
  { value: "comprobante.anulado", label: "Anulado", description: "Baja aceptada." },
];

export type WebhookConfig = {
  url: string;
  events: WebhookEvento[];
  activo: boolean;
  secret?: string;
};

export type EntregaWebhook = {
  id: string;
  api_key_id: string;
  evento: string;
  comprobante_id?: string;
  estado: "pending" | "processing" | "done" | "failed";
  intentos: number;
  respuesta_status: number;
  ultimo_error?: string;
  creado_en: string;
  actualizado_en: string;
};

export const ENTREGA_LABEL: Record<EntregaWebhook["estado"], string> = {
  pending: "Pendiente",
  processing: "Enviando",
  done: "Entregado",
  failed: "Fallido",
};
