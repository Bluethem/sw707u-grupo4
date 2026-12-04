/** IGV rate for gravado lines (preview; API is source of truth on emit). */
export const IGV_RATE = 0.18;

export type SaleLinePreview = {
  cantidad: number;
  precioUnitario: number;
  /** true = gravado (IGV applies) */
  gravado: boolean;
};

export type SaleTotalsPreview = {
  valorVenta: number;
  igv: number;
  total: number;
};

function roundMoney(n: number): number {
  return Math.round(n * 100) / 100;
}

export function previewLineSubtotal(line: SaleLinePreview): number {
  return roundMoney(line.cantidad * line.precioUnitario);
}

/**
 * Client-side totals, mirroring the backend (domain.CalcularLinea): catalog
 * prices INCLUDE IGV. For a gravado line the IGV is extracted
 * (valor = total / 1.18); exonerado/inafecto lines add their full amount to
 * valor venta and total with no IGV.
 */
export function previewSaleTotals(lines: SaleLinePreview[]): SaleTotalsPreview {
  let valorVenta = 0;
  let igv = 0;
  let total = 0;
  for (const line of lines) {
    const lineTotal = previewLineSubtotal(line);
    const lineValor = line.gravado ? roundMoney(lineTotal / (1 + IGV_RATE)) : lineTotal;
    valorVenta += lineValor;
    igv += lineTotal - lineValor;
    total += lineTotal;
  }
  return { valorVenta: roundMoney(valorVenta), igv: roundMoney(igv), total: roundMoney(total) };
}

export function formatMoney(amount: number, currency = "PEN"): string {
  return new Intl.NumberFormat("es-PE", {
    style: "currency",
    currency,
    minimumFractionDigits: 2,
  }).format(amount);
}

/** API amounts are decimal strings (shopspring/decimal JSON). */
export function formatMoneyDecimal(value: string, currency = "PEN"): string {
  const n = parseFloat(value);
  return formatMoney(Number.isFinite(n) ? n : 0, currency);
}
