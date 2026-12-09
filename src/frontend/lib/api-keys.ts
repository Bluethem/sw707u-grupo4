export type Scope =
  | "comprobantes:write"
  | "comprobantes:read"
  | "catalogo:read"
  | "catalogo:write"
  | "clientes:write"
  | "clientes:read";

export const SCOPES: { value: Scope; label: string; description: string }[] = [
  { value: "comprobantes:write", label: "Emitir comprobantes", description: "Boletas y facturas." },
  { value: "comprobantes:read", label: "Consultar comprobantes", description: "Estado, PDF, XML y CDR." },
  { value: "catalogo:read", label: "Leer catálogo", description: "Productos y series." },
  { value: "catalogo:write", label: "Escribir catálogo", description: "Crear y editar productos." },
  { value: "clientes:write", label: "Escribir clientes", description: "Crear y editar clientes." },
  { value: "clientes:read", label: "Leer clientes", description: "Listar y consultar clientes." },
];

export const SCOPES_POR_DEFECTO: Scope[] = [
  "comprobantes:write",
  "comprobantes:read",
  "catalogo:read",
  "clientes:read",
];

export type APIKeyItem = {
  id: string;
  empresa_id: string;
  nombre: string;
  key_prefix: string;
  scopes: Scope[];
  rate_limit_per_min: number;
  daily_request_limit: number;
  activo: boolean;
  creado_por?: string | null;
  creado_por_email?: string;
  webhook_url?: string;
  webhook_events?: string[];
  webhook_activo?: boolean;
  creado_en: string;
  ultimo_uso_en?: string | null;
};

export type APIKeyCreada = APIKeyItem & { key: string };

export type UsoDia = {
  requests: number;
  "2xx": number;
  "4xx": number;
  "5xx": number;
  "429": number;
};

export type ConsumoKey = APIKeyItem & { uso: UsoDia };

export type ConsumoResponse = {
  fecha: string;
  keys: ConsumoKey[];
  empresa: {
    comprobantes_emitidos: number;
    envios_sunat: number;
  };
};

export function etiquetaScope(scope: Scope): string {
  return SCOPES.find((s) => s.value === scope)?.label ?? scope;
}
