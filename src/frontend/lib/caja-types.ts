export type TipoComprobante = "boleta" | "factura" | "nota_credito";

export const TIPO_COMPROBANTE_LABEL: Record<string, string> = {
  boleta: "Boleta",
  factura: "Factura",
  nota_credito: "Nota de crédito",
};

export type ProductoItem = {
  id: string;
  codigo: string;
  descripcion: string;
  precio: string;
  afectacion: string;
  controla_stock: boolean;
  activo: boolean;
  stock?: number;
};

export type ClienteItem = {
  id: string;
  tipo_doc: string;
  numero: string;
  razon_social: string;
  direccion: string;
  correo: string;
  activo: boolean;
};

export type SerieItem = {
  empresa_id: string;
  tipo: TipoComprobante;
  serie: string;
  siguiente: number;
  activa: boolean;
};

export type CartLine = {
  productoId: string;
  codigo: string;
  descripcion: string;
  precioUnitario: string;
  afectacion: string;
  cantidad: number;
};

export type ComprobanteEmitido = {
  id: string;
  tipo: TipoComprobante;
  serie: string;
  numero: number;
  estado: string;
  total: string;
};

export type ComprobanteCliente = {
  tipo_doc: string;
  numero: string;
  razon_social: string;
};

export type ComprobanteLinea = {
  /** Id de la línea; lo usa la nota de crédito para devolver por ítem. */
  id?: number;
  /** Unidades ya devueltas con notas de crédito vigentes. */
  acreditado?: number;
  producto_id: string;
  /** Copia del catálogo al emitir; vacío en líneas anteriores a la migración 000008. */
  codigo?: string;
  descripcion?: string;
  unidad?: string;
  cantidad: number;
  precio_unitario: string;
  afectacion: string;
  valor_venta: string;
  igv: string;
  total: string;
};

/** GET /api/v1/comprobantes and GET /api/v1/comprobantes/{id} */
export type ComprobanteItem = {
  id: string;
  tipo: TipoComprobante;
  serie: string;
  numero: number;
  estado: string;
  cliente: ComprobanteCliente | null;
  valor_venta: string;
  igv: string;
  total: string;
  idempotency_key: string;
  baja_motivo?: string;
  creado_en?: string;
  /** Código y mensaje de la constancia (CDR) de SUNAT. */
  sunat_codigo?: string;
  sunat_mensaje?: string;
  /** Solo en notas de crédito: comprobante que modifica. */
  referencia?: {
    id: string;
    tipo: string;
    serie: string;
    numero: number;
    motivo: string;
    sustento: string;
  } | null;
  /** Solo en facturas y boletas: notas de crédito emitidas sobre él. */
  notas_credito?: { id: string; serie: string; numero: number; estado: string; motivo: string; total: string }[];
  lineas: ComprobanteLinea[];
};

/** GET/POST /api/v1/resumenes */
export type ResumenComprobanteItem = {
  comprobante_id: string;
  anulado: boolean;
  tipo?: TipoComprobante | string;
  serie?: string;
  numero?: number;
  estado?: string;
};

export type ResumenDiarioItem = {
  id: string;
  empresa_id: string;
  fecha: string;
  correlativo: number;
  estado: string;
  ticket: string;
  creado_en: string;
  comprobantes: ResumenComprobanteItem[];
};

export type Paginated<T> = {
  items: T[];
  total: number;
};
