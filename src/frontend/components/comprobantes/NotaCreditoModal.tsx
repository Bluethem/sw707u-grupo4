"use client";

import { useEffect, useMemo, useState } from "react";
import { Button } from "@/components/ui";
import { ModalShell } from "@/components/admin/ModalShell";
import { selectFieldStyle, tdStyle, thStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";
import type { ComprobanteItem } from "@/lib/caja-types";
import { formatMoneyDecimal } from "@/lib/money";

type Opcion = { codigo: string; descripcion: string };

/** Motivos que devuelven el comprobante completo (catálogo 09). */
const MOTIVOS_TOTALES = new Set(["01", "06"]);

type Props = {
  open: boolean;
  comprobante: ComprobanteItem;
  onClose: () => void;
  onEmitida: (nota: ComprobanteItem) => void;
};

export function NotaCreditoModal({ open, comprobante, onClose, onEmitida }: Props) {
  const [motivos, setMotivos] = useState<Opcion[]>([]);
  const [motivo, setMotivo] = useState("");
  const [sustento, setSustento] = useState("");
  const [cantidades, setCantidades] = useState<Record<number, number>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [key, setKey] = useState("");

  const yaAcreditado = comprobante.lineas.some((l) => (l.acreditado ?? 0) > 0);

  useEffect(() => {
    if (!open) return;
    setError(null);
    setKey(crypto.randomUUID());
    apiFetch<{ motivos_nota_credito?: Opcion[] }>("/api/v1/catalogos-sunat")
      .then((r) => {
        const lista = r.motivos_nota_credito ?? [];
        setMotivos(lista);
        const preferido = lista.find((m) => !(yaAcreditado && MOTIVOS_TOTALES.has(m.codigo)));
        setMotivo((m) => m || preferido?.codigo || "");
      })
      .catch(() => setMotivos([]));
  }, [open, yaAcreditado]);

  const total = MOTIVOS_TOTALES.has(motivo);

  const montoEstimado = useMemo(() => {
    let suma = 0;
    for (const l of comprobante.lineas) {
      const id = l.id ?? 0;
      const cant = total ? l.cantidad : (cantidades[id] ?? 0);
      if (l.cantidad > 0) suma += (Number(l.total) / l.cantidad) * cant;
    }
    return suma.toFixed(2);
  }, [comprobante.lineas, cantidades, total]);

  async function emitir() {
    setError(null);
    if (!motivo) {
      setError("Elige el motivo.");
      return;
    }
    if (!sustento.trim()) {
      setError("Escribe el sustento (por qué se emite la nota).");
      return;
    }
    const body: Record<string, unknown> = { motivo, sustento: sustento.trim() };
    if (!total) {
      const lineas = comprobante.lineas
        .map((l) => ({ linea_id: l.id ?? 0, cantidad: cantidades[l.id ?? 0] ?? 0 }))
        .filter((l) => l.cantidad > 0);
      if (lineas.length === 0) {
        setError("Indica cuántas unidades se devuelven.");
        return;
      }
      body.lineas = lineas;
    }
    setBusy(true);
    try {
      const nota = await apiFetch<ComprobanteItem>(`/api/v1/comprobantes/${comprobante.id}/nota-credito`, {
        method: "POST",
        body,
        idempotencyKey: key,
      });
      onEmitida(nota);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo emitir la nota de crédito");
    } finally {
      setBusy(false);
    }
  }

  const labelStyle: React.CSSProperties = {
    display: "block",
    fontSize: "12px",
    color: "var(--color-warm-gray)",
    marginBottom: 4,
  };

  return (
    <ModalShell open={open} title="Emitir nota de crédito" onClose={onClose} maxWidth={640}>
      <p style={{ margin: "0 0 var(--spacing-12)", fontSize: "var(--text-body)", color: "var(--color-warm-gray)" }}>
        Devuelve o corrige {comprobante.serie}-{comprobante.numero}. Se envía a SUNAT como un comprobante nuevo que
        referencia al original. Cuando SUNAT la acepta, los productos devueltos vuelven al stock.
      </p>

      <label style={labelStyle}>Motivo (catálogo 09 de SUNAT)</label>
      <select
        value={motivo}
        onChange={(e) => setMotivo(e.target.value)}
        style={{ ...selectFieldStyle, width: "100%", marginBottom: "var(--spacing-12)" }}
      >
        {motivos.map((m) => (
          <option key={m.codigo} value={m.codigo} disabled={yaAcreditado && MOTIVOS_TOTALES.has(m.codigo)}>
            {m.codigo} · {m.descripcion}
          </option>
        ))}
      </select>
      {yaAcreditado ? (
        <p style={{ margin: "-4px 0 var(--spacing-12)", fontSize: "12px", color: "var(--color-warm-gray)" }}>
          Este comprobante ya tiene notas de crédito: solo se puede devolver por ítem.
        </p>
      ) : null}

      <label style={labelStyle}>Sustento</label>
      <textarea
        value={sustento}
        maxLength={250}
        onChange={(e) => setSustento(e.target.value)}
        rows={2}
        placeholder="Ej.: el cliente devolvió 2 unidades en buen estado"
        style={{
          ...selectFieldStyle,
          width: "100%",
          padding: "8px 12px",
          marginBottom: "var(--spacing-12)",
          resize: "vertical",
        }}
      />

      <table style={{ width: "100%", borderCollapse: "collapse", marginBottom: "var(--spacing-12)" }}>
        <thead>
          <tr>
            <th style={thStyle}>Producto</th>
            <th style={thStyle}>Vendido</th>
            <th style={thStyle}>Ya devuelto</th>
            <th style={thStyle}>Devolver</th>
          </tr>
        </thead>
        <tbody>
          {comprobante.lineas.map((l) => {
            const id = l.id ?? 0;
            const disponible = l.cantidad - (l.acreditado ?? 0);
            return (
              <tr key={id}>
                <td style={tdStyle}>{l.descripcion || l.producto_id}</td>
                <td style={tdStyle}>{l.cantidad}</td>
                <td style={tdStyle}>{l.acreditado ?? 0}</td>
                <td style={tdStyle}>
                  {total ? (
                    l.cantidad
                  ) : (
                    <input
                      type="number"
                      min={0}
                      max={disponible}
                      value={cantidades[id] ?? 0}
                      disabled={disponible <= 0}
                      aria-label={`Unidades a devolver de ${l.descripcion || l.producto_id}`}
                      onChange={(e) => {
                        const v = Math.max(0, Math.min(disponible, Math.floor(Number(e.target.value) || 0)));
                        setCantidades((c) => ({ ...c, [id]: v }));
                      }}
                      style={{ ...selectFieldStyle, width: 80 }}
                    />
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>

      <p style={{ margin: "0 0 var(--spacing-12)", fontSize: "var(--text-body)" }}>
        Monto aproximado de la nota: <strong>{formatMoneyDecimal(montoEstimado)}</strong>
      </p>
      {error ? (
        <p style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)", fontSize: "var(--text-body)" }}>
          {error}
        </p>
      ) : null}
      <div style={{ display: "flex", justifyContent: "flex-end", gap: "var(--spacing-8)" }}>
        <Button type="button" variant="ghost" onClick={onClose} disabled={busy}>
          Cancelar
        </Button>
        <Button type="button" onClick={() => void emitir()} disabled={busy}>
          {busy ? "Emitiendo…" : "Emitir nota de crédito"}
        </Button>
      </div>
    </ModalShell>
  );
}
