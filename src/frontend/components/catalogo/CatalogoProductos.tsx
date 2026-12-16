"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Card, Input } from "@/components/ui";
import { tdStyle, thStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";
import type { Paginated, ProductoItem } from "@/lib/caja-types";
import { formatMoneyDecimal } from "@/lib/money";

type Producto = ProductoItem & { unidad?: string };

const POR_PAGINA = 50;

const AFECTACION: Record<string, string> = {
  gravado: "Gravado (incluye IGV)",
  exonerado: "Exonerado",
  inafecto: "Inafecto",
  "10": "Gravado (incluye IGV)",
  "20": "Exonerado",
  "30": "Inafecto",
};

// Catálogo de solo lectura: el cajero consulta precio y stock de un producto
// sin tener que agregarlo a una venta. No puede crear, editar ni ajustar stock.
export function CatalogoProductos() {
  const router = useRouter();
  const [query, setQuery] = useState("");
  const [soloConStock, setSoloConStock] = useState(false);
  const [pagina, setPagina] = useState(0);
  const [items, setItems] = useState<Producto[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | undefined>();

  const load = useCallback(async () => {
    setLoading(true);
    setError(undefined);
    const params = new URLSearchParams({
      activo: "true", limit: String(POR_PAGINA), offset: String(pagina * POR_PAGINA),
    });
    const q = query.trim();
    if (q) params.set("q", q);
    try {
      const data = await apiFetch<Paginated<Producto>>(`/api/v1/productos?${params}`);
      setItems(data.items ?? []);
      setTotal(data.total ?? 0);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) { router.replace("/login"); return; }
      setError(e instanceof Error ? e.message : "No se pudo cargar el catálogo");
      setItems([]);
      setTotal(0);
    } finally {
      setLoading(false);
    }
  }, [query, pagina, router]);

  useEffect(() => {
    const t = window.setTimeout(() => { void load(); }, 250);
    return () => window.clearTimeout(t);
  }, [load]);

  const visibles = soloConStock
    ? items.filter((p) => !p.controla_stock || (p.stock ?? 0) > 0)
    : items;
  const paginas = Math.max(1, Math.ceil(total / POR_PAGINA));

  return (
    <Card style={{ padding: "var(--spacing-16)", boxShadow: "none" }}>
      <p style={{ margin: "0 0 var(--spacing-16)", color: "var(--color-warm-gray)", fontSize: "var(--text-body)" }}>
        Consulta el precio y el stock de los productos activos de tu empresa. Es solo de consulta:
        para vender, ve a la Caja.
      </p>
      <div style={{
        display: "flex", flexWrap: "wrap", gap: "var(--spacing-12)",
        marginBottom: "var(--spacing-16)", alignItems: "flex-end",
      }}>
        <div style={{ flex: "1 1 220px", maxWidth: "360px" }}>
          <Input
            label="Buscar"
            placeholder="Código o descripción"
            value={query}
            autoFocus
            onChange={(ev) => { setQuery(ev.target.value); setPagina(0); }}
          />
        </div>
        <label style={{ display: "flex", gap: "var(--spacing-8)", alignItems: "center", fontSize: "var(--text-body)", paddingBottom: "6px" }}>
          <input type="checkbox" checked={soloConStock} onChange={(ev) => setSoloConStock(ev.target.checked)} />
          Ocultar los agotados
        </label>
        <span style={{ fontSize: "13px", color: "var(--color-warm-gray)", paddingBottom: "6px" }}>
          {total} producto{total === 1 ? "" : "s"}
        </span>
      </div>

      {error && (
        <p role="alert" style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)" }}>{error}</p>
      )}

      {loading ? (
        <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>Cargando…</p>
      ) : visibles.length === 0 ? (
        <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>No hay productos que coincidan.</p>
      ) : (
        <div style={{ overflowX: "auto" }}>
          <table style={{ width: "100%", borderCollapse: "collapse" }}>
            <thead>
              <tr>
                <th style={thStyle}>Código</th>
                <th style={thStyle}>Descripción</th>
                <th style={thStyle}>Unidad</th>
                <th style={{ ...thStyle, textAlign: "right" }}>Precio</th>
                <th style={thStyle}>IGV</th>
                <th style={{ ...thStyle, textAlign: "right" }}>Stock</th>
              </tr>
            </thead>
            <tbody>
              {visibles.map((p) => {
                const stock = p.controla_stock ? (p.stock ?? 0) : null;
                return (
                  <tr key={p.id}>
                    <td style={tdStyle}>{p.codigo}</td>
                    <td style={tdStyle}>{p.descripcion}</td>
                    <td style={tdStyle}>{p.unidad ?? "—"}</td>
                    <td style={{ ...tdStyle, textAlign: "right", whiteSpace: "nowrap" }}>{formatMoneyDecimal(p.precio)}</td>
                    <td style={tdStyle}>{AFECTACION[p.afectacion] ?? p.afectacion}</td>
                    <td style={{
                      ...tdStyle, textAlign: "right",
                      color: stock !== null && stock <= 0 ? "var(--color-error-text)" : undefined,
                    }}>
                      {stock === null ? "Sin control" : stock <= 0 ? "Agotado" : String(stock)}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}

      {paginas > 1 && (
        <div style={{ display: "flex", gap: "var(--spacing-8)", alignItems: "center", marginTop: "var(--spacing-12)", fontSize: "13px" }}>
          <button type="button" disabled={pagina === 0} onClick={() => setPagina((p) => p - 1)}>Anterior</button>
          <span>Página {pagina + 1} de {paginas}</span>
          <button type="button" disabled={pagina + 1 >= paginas} onClick={() => setPagina((p) => p + 1)}>Siguiente</button>
        </div>
      )}
    </Card>
  );
}
