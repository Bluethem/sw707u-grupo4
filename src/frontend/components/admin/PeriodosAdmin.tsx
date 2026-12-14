"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui";
import { ApiError, apiFetch, getApiBaseUrl } from "@/lib/api";
import { getToken } from "@/lib/auth";
import { formatMoneyDecimal } from "@/lib/money";
import { selectFieldStyle, tdStyle, thStyle } from "./table-styles";

type Estimacion = {
  ingresos_netos: string;
  declara_igv: boolean;
  igv_ventas: string;
  igv_compras: string | null;
  igv_resultado: string;
  renta_tasa: string | null;
  renta: string;
  cuota_rus: string | null;
  categoria_rus: number;
  total_estimado: string;
  notas: string[];
};

type Periodo = {
  periodo: string;
  emitidos: number;
  notas_credito: number;
  anulados: number;
  rechazados: number;
  pendientes: number;
  ventas: { gravadas: string; exoneradas: string; inafectas: string; igv: string; total: string };
  vence: string | null;
  cerrado: boolean;
  igv_compras: string | null;
  notas: string;
  estimacion: Estimacion | null;
};

type Respuesta = {
  anio: number;
  regimen: { codigo: string; nombre: string } | null;
  digito_ruc: number;
  uit: string;
  periodos: Periodo[];
};

const MESES = ["Ene", "Feb", "Mar", "Abr", "May", "Jun", "Jul", "Ago", "Set", "Oct", "Nov", "Dic"];

function nombreMes(periodo: string): string {
  const [anio, mes] = periodo.split("-");
  return `${MESES[Number(mes) - 1] ?? mes} ${anio}`;
}

const cardSurface: React.CSSProperties = {
  background: "var(--color-pure-white)",
  borderRadius: "var(--radius-cards)",
  border: "1px solid var(--color-stone-border)",
  padding: "var(--spacing-16)",
  marginBottom: "var(--spacing-16)",
};

export function PeriodosAdmin() {
  const anioActual = new Date().getFullYear();
  const [anio, setAnio] = useState(anioActual);
  const [data, setData] = useState<Respuesta | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [abierto, setAbierto] = useState<string | null>(null);
  const [igvCompras, setIgvCompras] = useState("");
  const [notas, setNotas] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    setError(null);
    try {
      setData(await apiFetch<Respuesta>(`/api/v1/periodos?anio=${anio}`));
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudieron cargar los periodos");
    }
  }, [anio]);

  useEffect(() => {
    void load();
  }, [load]);

  function abrir(p: Periodo) {
    if (abierto === p.periodo) {
      setAbierto(null);
      return;
    }
    setAbierto(p.periodo);
    setIgvCompras(p.igv_compras ?? "");
    setNotas(p.notas ?? "");
  }

  async function guardar(periodo: string) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(`/api/v1/periodos/${periodo}`, {
        method: "PUT",
        body: { igv_compras: igvCompras.trim() === "" ? null : igvCompras.trim(), notas },
      });
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo guardar");
    } finally {
      setBusy(false);
    }
  }

  async function cerrar(periodo: string, cerrado: boolean) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(`/api/v1/periodos/${periodo}/cerrar`, { method: "POST", body: { cerrado } });
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo actualizar el periodo");
    } finally {
      setBusy(false);
    }
  }

  async function descargar(desde: string, hasta: string) {
    setError(null);
    const token = getToken();
    try {
      const res = await fetch(`${getApiBaseUrl()}/api/v1/periodos/registro-ventas.csv?desde=${desde}&hasta=${hasta}`, {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      });
      if (!res.ok) throw new ApiError("No se pudo descargar el registro de ventas", res.status);
      const url = URL.createObjectURL(await res.blob());
      const a = document.createElement("a");
      a.href = url;
      a.download = desde === hasta ? `registro-ventas_${desde}.csv` : `registro-ventas_${desde}_${hasta}.csv`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo descargar");
    }
  }

  const periodos = data?.periodos ?? [];
  const anios = Array.from({ length: 6 }, (_, i) => anioActual - i);

  return (
    <>
      <div style={{ display: "flex", flexWrap: "wrap", justifyContent: "space-between", gap: 12, marginBottom: 16 }}>
        <div>
          <h1
            style={{
              margin: 0,
              fontSize: "var(--text-subheading)",
              fontFamily: "var(--font-family-display)",
              fontWeight: "var(--font-weight-regular)",
            }}
          >
            Periodos tributarios
          </h1>
          <p style={{ margin: "4px 0 0", fontSize: "13px", color: "var(--color-warm-gray)", maxWidth: 720 }}>
            Resumen de cada mes para preparar la declaración mensual (Formulario 621 en SUNAT SOL). Los montos son una
            estimación de apoyo para la empresa y su contador: la declaración y el pago se hacen en SOL.
          </p>
        </div>
        <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
          <select value={anio} onChange={(e) => setAnio(Number(e.target.value))} style={selectFieldStyle} aria-label="Año">
            {anios.map((a) => (
              <option key={a} value={a}>
                {a}
              </option>
            ))}
          </select>
          <Button type="button" variant="ghost" onClick={() => void descargar(`${anio}-01`, `${anio}-12`)}>
            Registro de ventas {anio} (CSV)
          </Button>
        </div>
      </div>

      {data && !data.regimen ? (
        <p style={{ ...cardSurface, color: "var(--color-error-text)" }}>
          Tu empresa no tiene régimen tributario. Configúralo en{" "}
          <Link href="/admin/empresa" style={{ color: "var(--color-cyan-edge)" }}>
            Empresa
          </Link>{" "}
          para ver la estimación de IGV y renta.
        </p>
      ) : data?.regimen ? (
        <p style={{ margin: "0 0 12px", fontSize: "13px", color: "var(--color-warm-gray)" }}>
          Régimen: <strong>{data.regimen.nombre}</strong> · último dígito del RUC: {data.digito_ruc} · UIT S/{" "}
          {data.uit}
        </p>
      ) : null}
      {error ? <p style={{ color: "var(--color-error-text)" }}>{error}</p> : null}

      <div style={{ ...cardSurface, overflowX: "auto" }}>
        <table style={{ width: "100%", borderCollapse: "collapse", minWidth: 900 }}>
          <thead>
            <tr>
              <th style={thStyle}>Periodo</th>
              <th style={thStyle}>Comprobantes</th>
              <th style={{ ...thStyle, textAlign: "right" }}>Ventas (base)</th>
              <th style={{ ...thStyle, textAlign: "right" }}>IGV ventas</th>
              <th style={{ ...thStyle, textAlign: "right" }}>IGV a pagar*</th>
              <th style={{ ...thStyle, textAlign: "right" }}>Renta*</th>
              <th style={thStyle}>Vence</th>
              <th style={thStyle}>Estado</th>
              <th style={thStyle} />
            </tr>
          </thead>
          <tbody>
            {periodos.length === 0 ? (
              <tr>
                <td style={tdStyle} colSpan={9}>
                  Sin periodos para {anio}.
                </td>
              </tr>
            ) : null}
            {[...periodos].reverse().map((p) => {
              const e = p.estimacion;
              const base = Number(p.ventas.gravadas) + Number(p.ventas.exoneradas) + Number(p.ventas.inafectas);
              return (
                <PeriodoFila
                  key={p.periodo}
                  p={p}
                  base={base.toFixed(2)}
                  e={e}
                  abierto={abierto === p.periodo}
                  onAbrir={() => abrir(p)}
                  igvCompras={igvCompras}
                  setIgvCompras={setIgvCompras}
                  notas={notas}
                  setNotas={setNotas}
                  busy={busy}
                  onGuardar={() => void guardar(p.periodo)}
                  onCerrar={(c) => void cerrar(p.periodo, c)}
                  onDescargar={() => void descargar(p.periodo, p.periodo)}
                />
              );
            })}
          </tbody>
        </table>
        <p style={{ margin: "12px 0 0", fontSize: "12px", color: "var(--color-warm-gray)" }}>
          * Estimación para una empresa sin saldo a favor anterior, detracciones, retenciones ni percepciones. Las notas
          de crédito restan; los comprobantes anulados y rechazados no cuentan. Las fechas de vencimiento salen del
          cronograma de SUNAT que mantiene el administrador de la plataforma.
        </p>
      </div>
    </>
  );
}

type FilaProps = {
  p: Periodo;
  base: string;
  e: Estimacion | null;
  abierto: boolean;
  onAbrir: () => void;
  igvCompras: string;
  setIgvCompras: (v: string) => void;
  notas: string;
  setNotas: (v: string) => void;
  busy: boolean;
  onGuardar: () => void;
  onCerrar: (cerrado: boolean) => void;
  onDescargar: () => void;
};

function PeriodoFila(props: FilaProps) {
  const { p, base, e, abierto } = props;
  const igv = e && e.declara_igv ? Number(e.igv_resultado) : null;
  return (
    <>
      <tr>
        <td style={tdStyle}>{nombreMes(p.periodo)}</td>
        <td style={tdStyle}>
          {p.emitidos}
          {p.notas_credito ? <span style={{ color: "var(--color-warm-gray)" }}> · {p.notas_credito} NC</span> : null}
          {p.anulados ? <span style={{ color: "var(--color-warm-gray)" }}> · {p.anulados} anul.</span> : null}
          {p.pendientes ? <span style={{ color: "#b45309" }}> · {p.pendientes} pend.</span> : null}
        </td>
        <td style={{ ...tdStyle, textAlign: "right" }}>{formatMoneyDecimal(base)}</td>
        <td style={{ ...tdStyle, textAlign: "right" }}>{formatMoneyDecimal(p.ventas.igv)}</td>
        <td style={{ ...tdStyle, textAlign: "right" }}>
          {igv === null ? "—" : igv < 0 ? `Saldo a favor ${formatMoneyDecimal(String(-igv))}` : formatMoneyDecimal(String(igv))}
        </td>
        <td style={{ ...tdStyle, textAlign: "right" }}>
          {e ? (e.cuota_rus ? `Cuota RUS ${formatMoneyDecimal(e.cuota_rus)}` : formatMoneyDecimal(e.renta)) : "—"}
        </td>
        <td style={tdStyle}>{p.vence ?? <span style={{ color: "var(--color-warm-gray)" }}>sin cronograma</span>}</td>
        <td style={tdStyle}>{p.cerrado ? "Declarado" : "Abierto"}</td>
        <td style={{ ...tdStyle, whiteSpace: "nowrap" }}>
          <Button type="button" variant="ghost" onClick={props.onAbrir}>
            {abierto ? "Cerrar detalle" : "Detalle"}
          </Button>
        </td>
      </tr>
      {abierto ? (
        <tr>
          <td colSpan={9} style={{ ...tdStyle, background: "var(--color-stone-surface, #fafaf9)" }}>
            <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(260px, 1fr))", gap: 16 }}>
              <div style={{ fontSize: "13px" }}>
                <strong>Ventas</strong>
                <div>Gravadas: {formatMoneyDecimal(p.ventas.gravadas)}</div>
                <div>Exoneradas: {formatMoneyDecimal(p.ventas.exoneradas)}</div>
                <div>Inafectas: {formatMoneyDecimal(p.ventas.inafectas)}</div>
                <div>IGV: {formatMoneyDecimal(p.ventas.igv)}</div>
                <div>Total: {formatMoneyDecimal(p.ventas.total)}</div>
                {e ? (
                  <>
                    <strong style={{ display: "block", marginTop: 8 }}>Estimación</strong>
                    {e.declara_igv ? (
                      <div>
                        IGV {formatMoneyDecimal(e.igv_ventas)} − compras {formatMoneyDecimal(e.igv_compras ?? "0")} ={" "}
                        {formatMoneyDecimal(e.igv_resultado)}
                      </div>
                    ) : null}
                    {e.renta_tasa ? (
                      <div>
                        Renta: {(Number(e.renta_tasa) * 100).toFixed(1)} % de {formatMoneyDecimal(e.ingresos_netos)} ={" "}
                        {formatMoneyDecimal(e.renta)}
                      </div>
                    ) : null}
                    {e.cuota_rus ? (
                      <div>
                        Nuevo RUS categoría {e.categoria_rus}: cuota {formatMoneyDecimal(e.cuota_rus)}
                      </div>
                    ) : null}
                    <div>
                      <strong>Total estimado: {formatMoneyDecimal(e.total_estimado)}</strong>
                    </div>
                    {e.notas.map((n) => (
                      <div key={n} style={{ color: "var(--color-warm-gray)", marginTop: 4 }}>
                        • {n}
                      </div>
                    ))}
                  </>
                ) : null}
              </div>
              <div style={{ display: "flex", flexDirection: "column", gap: 8, fontSize: "13px" }}>
                <label>
                  IGV de compras del mes (opcional, lo indica el contador)
                  <input
                    value={props.igvCompras}
                    onChange={(ev) => props.setIgvCompras(ev.target.value)}
                    disabled={p.cerrado}
                    inputMode="decimal"
                    placeholder="0.00"
                    style={{ ...selectFieldStyle, width: "100%", marginTop: 4 }}
                  />
                </label>
                <label>
                  Notas
                  <textarea
                    value={props.notas}
                    onChange={(ev) => props.setNotas(ev.target.value)}
                    disabled={p.cerrado}
                    rows={2}
                    style={{ ...selectFieldStyle, width: "100%", marginTop: 4, padding: "6px 12px" }}
                  />
                </label>
                <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
                  {!p.cerrado ? (
                    <Button type="button" variant="ghost" disabled={props.busy} onClick={props.onGuardar}>
                      Guardar
                    </Button>
                  ) : null}
                  <Button type="button" variant="ghost" onClick={props.onDescargar}>
                    Registro de ventas del mes (CSV)
                  </Button>
                  <Button type="button" variant="ghost" disabled={props.busy} onClick={() => props.onCerrar(!p.cerrado)}>
                    {p.cerrado ? "Reabrir periodo" : "Marcar como declarado"}
                  </Button>
                </div>
              </div>
            </div>
          </td>
        </tr>
      ) : null}
    </>
  );
}
