"use client";

import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui";
import { selectFieldStyle, tdStyle, thStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";

type Regimen = {
  codigo: string;
  nombre: string;
  descripcion: string;
  permite_factura: boolean;
  declara_igv: boolean;
  tasa_renta: string | null;
  tasa_renta_exceso: string | null;
  tope_uit_anual: string | null;
  cuota1: string | null;
  tope1: string | null;
  cuota2: string | null;
  tope2: string | null;
  habilitado: boolean;
};

type FilaCronograma = { periodo: string; digito: number; vence: string };

const MESES = ["Enero", "Febrero", "Marzo", "Abril", "Mayo", "Junio", "Julio", "Agosto", "Setiembre", "Octubre", "Noviembre", "Diciembre"];

const card: React.CSSProperties = {
  background: "var(--color-pure-white)",
  borderRadius: "var(--radius-cards)",
  border: "1px solid var(--color-stone-border)",
  padding: "var(--spacing-16)",
  marginBottom: "var(--spacing-16)",
  overflowX: "auto",
};

const h2: React.CSSProperties = { margin: "0 0 8px", fontSize: "var(--text-body-lg)", fontWeight: "var(--font-weight-medium)" };
const ayuda: React.CSSProperties = { margin: "0 0 12px", fontSize: "13px", color: "var(--color-warm-gray)" };

export function TributarioPanel() {
  return (
    <>
      <h1
        style={{
          margin: "0 0 16px",
          fontSize: "var(--text-subheading)",
          fontFamily: "var(--font-family-display)",
          fontWeight: "var(--font-weight-regular)",
        }}
      >
        Regímenes y cronograma tributario
      </h1>
      <RegimenesEditor />
      <CronogramaEditor />
    </>
  );
}

function RegimenesEditor() {
  const [regs, setRegs] = useState<Regimen[]>([]);
  const [editando, setEditando] = useState<Regimen | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const load = useCallback(async () => {
    try {
      setRegs(await apiFetch<Regimen[]>("/api/v1/plataforma/regimenes"));
    } catch (e) {
      setMsg({ ok: false, text: e instanceof ApiError ? e.message : "No se pudieron cargar los regímenes" });
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function guardar() {
    if (!editando) return;
    setMsg(null);
    try {
      await apiFetch(`/api/v1/plataforma/regimenes/${editando.codigo}`, { method: "PUT", body: editando });
      setEditando(null);
      setMsg({ ok: true, text: "Régimen actualizado." });
      await load();
    } catch (e) {
      setMsg({ ok: false, text: e instanceof ApiError ? e.message : "No se pudo guardar" });
    }
  }

  const campo = (k: keyof Regimen, label: string) =>
    editando ? (
      <label style={{ display: "flex", flexDirection: "column", fontSize: "12px", gap: 4 }}>
        {label}
        <input
          value={(editando[k] as string | null) ?? ""}
          onChange={(e) => setEditando({ ...editando, [k]: e.target.value.trim() === "" ? null : e.target.value })}
          inputMode="decimal"
          style={selectFieldStyle}
        />
      </label>
    ) : null;

  const pct = (v: string | null) => (v ? `${(Number(v) * 100).toFixed(2).replace(/\.?0+$/, "")} %` : "—");

  return (
    <section style={card}>
      <h2 style={h2}>Regímenes tributarios</h2>
      <p style={ayuda}>
        Tasas del pago a cuenta mensual de renta y cuotas del Nuevo RUS que usa la estimación de los periodos. Cada
        empresa declara su régimen al registrarse; verifícalo en su ficha RUC al aprobarla. Revisa estos valores cada año
        con la normativa vigente.
      </p>
      {msg ? <p style={{ color: msg.ok ? "var(--color-cyan-edge)" : "var(--color-error-text)" }}>{msg.text}</p> : null}
      <table style={{ width: "100%", borderCollapse: "collapse", minWidth: 760 }}>
        <thead>
          <tr>
            <th style={thStyle}>Régimen</th>
            <th style={thStyle}>Facturas</th>
            <th style={thStyle}>IGV</th>
            <th style={thStyle}>Renta mensual</th>
            <th style={thStyle}>Cuotas RUS</th>
            <th style={thStyle}>Habilitado</th>
            <th style={thStyle} />
          </tr>
        </thead>
        <tbody>
          {regs.map((r) => (
            <tr key={r.codigo}>
              <td style={tdStyle}>
                <strong>{r.nombre}</strong>
                <div style={{ fontSize: "12px", color: "var(--color-warm-gray)" }}>{r.descripcion}</div>
              </td>
              <td style={tdStyle}>{r.permite_factura ? "Sí" : "No (solo boletas)"}</td>
              <td style={tdStyle}>{r.declara_igv ? "Sí" : "No"}</td>
              <td style={tdStyle}>
                {pct(r.tasa_renta)}
                {r.tasa_renta_exceso ? ` / ${pct(r.tasa_renta_exceso)} sobre ${r.tope_uit_anual} UIT` : ""}
              </td>
              <td style={tdStyle}>
                {r.cuota1 ? `S/ ${r.cuota1} hasta ${r.tope1}; S/ ${r.cuota2} hasta ${r.tope2}` : "—"}
              </td>
              <td style={tdStyle}>{r.habilitado ? "Sí" : "No"}</td>
              <td style={tdStyle}>
                <Button type="button" variant="ghost" onClick={() => setEditando({ ...r })}>
                  Editar
                </Button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {editando ? (
        <div style={{ marginTop: 16, borderTop: "1px solid var(--color-stone-border)", paddingTop: 12 }}>
          <strong>Editar {editando.nombre}</strong>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(160px, 1fr))", gap: 12, marginTop: 8 }}>
            <label style={{ display: "flex", flexDirection: "column", fontSize: "12px", gap: 4 }}>
              Nombre
              <input
                value={editando.nombre}
                onChange={(e) => setEditando({ ...editando, nombre: e.target.value })}
                style={selectFieldStyle}
              />
            </label>
            {editando.codigo === "rus" ? (
              <>
                {campo("cuota1", "Cuota categoría 1 (S/)")}
                {campo("tope1", "Tope categoría 1 (S/ por mes)")}
                {campo("cuota2", "Cuota categoría 2 (S/)")}
                {campo("tope2", "Tope categoría 2 (S/ por mes)")}
              </>
            ) : (
              <>
                {campo("tasa_renta", "Tasa renta (ej. 0.015)")}
                {editando.codigo === "mype" ? campo("tasa_renta_exceso", "Tasa sobre el tope") : null}
                {editando.codigo === "mype" ? campo("tope_uit_anual", "Tope (UIT al año)") : null}
              </>
            )}
            <label style={{ display: "flex", alignItems: "center", gap: 6, fontSize: "13px" }}>
              <input
                type="checkbox"
                checked={editando.habilitado}
                onChange={(e) => setEditando({ ...editando, habilitado: e.target.checked })}
              />
              Habilitado en el alta de empresas
            </label>
          </div>
          <label style={{ display: "flex", flexDirection: "column", fontSize: "12px", gap: 4, marginTop: 12 }}>
            Descripción
            <input
              value={editando.descripcion}
              onChange={(e) => setEditando({ ...editando, descripcion: e.target.value })}
              style={selectFieldStyle}
            />
          </label>
          <div style={{ display: "flex", gap: 8, marginTop: 12 }}>
            <Button type="button" onClick={() => void guardar()}>
              Guardar
            </Button>
            <Button type="button" variant="ghost" onClick={() => setEditando(null)}>
              Cancelar
            </Button>
          </div>
        </div>
      ) : null}
    </section>
  );
}

function CronogramaEditor() {
  const anioActual = new Date().getFullYear();
  const [anio, setAnio] = useState(anioActual);
  const [grid, setGrid] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    setMsg(null);
    try {
      const r = await apiFetch<{ filas: FilaCronograma[] }>(`/api/v1/plataforma/cronograma?anio=${anio}`);
      const g: Record<string, string> = {};
      for (const f of r.filas) g[`${f.periodo}|${f.digito}`] = f.vence;
      setGrid(g);
    } catch (e) {
      setMsg({ ok: false, text: e instanceof ApiError ? e.message : "No se pudo cargar el cronograma" });
    }
  }, [anio]);

  useEffect(() => {
    void load();
  }, [load]);

  const periodos = Array.from({ length: 12 }, (_, i) => `${anio}-${String(i + 1).padStart(2, "0")}`);

  /** Copia la fecha del dígito 0 al resto de la fila (SUNAT agrupa dígitos en el mismo día a veces). */
  function rellenarFila(periodo: string) {
    const base = grid[`${periodo}|0`];
    if (!base) return;
    const g = { ...grid };
    for (let d = 1; d <= 9; d++) if (!g[`${periodo}|${d}`]) g[`${periodo}|${d}`] = base;
    setGrid(g);
  }

  async function guardar() {
    setBusy(true);
    setMsg(null);
    const filas: FilaCronograma[] = [];
    for (const [k, v] of Object.entries(grid)) {
      if (!v) continue;
      const [periodo, d] = k.split("|");
      filas.push({ periodo, digito: Number(d), vence: v });
    }
    try {
      await apiFetch(`/api/v1/plataforma/cronograma/${anio}`, { method: "PUT", body: { filas } });
      setMsg({ ok: true, text: `Cronograma ${anio} guardado (${filas.length} fechas).` });
      await load();
    } catch (e) {
      setMsg({ ok: false, text: e instanceof ApiError ? e.message : "No se pudo guardar" });
    } finally {
      setBusy(false);
    }
  }

  return (
    <section style={card}>
      <div style={{ display: "flex", justifyContent: "space-between", gap: 12, flexWrap: "wrap" }}>
        <h2 style={h2}>Cronograma de vencimientos</h2>
        <div style={{ display: "flex", gap: 8 }}>
          <select value={anio} onChange={(e) => setAnio(Number(e.target.value))} style={selectFieldStyle} aria-label="Año">
            {[anioActual - 1, anioActual, anioActual + 1].map((a) => (
              <option key={a} value={a}>
                {a}
              </option>
            ))}
          </select>
          <Button type="button" disabled={busy} onClick={() => void guardar()}>
            {busy ? "Guardando…" : "Guardar cronograma"}
          </Button>
        </div>
      </div>
      <p style={ayuda}>
        Copia las fechas del cronograma oficial que SUNAT publica cada año (obligaciones mensuales), según el último
        dígito del RUC. Con esto cada empresa ve cuándo vence su declaración y recibe el aviso en sus tareas.
      </p>
      {msg ? <p style={{ color: msg.ok ? "var(--color-cyan-edge)" : "var(--color-error-text)" }}>{msg.text}</p> : null}
      <table style={{ borderCollapse: "collapse", minWidth: 1100 }}>
        <thead>
          <tr>
            <th style={thStyle}>Periodo</th>
            {Array.from({ length: 10 }, (_, d) => (
              <th key={d} style={thStyle}>
                Dígito {d}
              </th>
            ))}
            <th style={thStyle} />
          </tr>
        </thead>
        <tbody>
          {periodos.map((p, i) => (
            <tr key={p}>
              <td style={tdStyle}>{MESES[i]}</td>
              {Array.from({ length: 10 }, (_, d) => (
                <td key={d} style={{ ...tdStyle, padding: "4px" }}>
                  <input
                    type="date"
                    value={grid[`${p}|${d}`] ?? ""}
                    onChange={(e) => setGrid({ ...grid, [`${p}|${d}`]: e.target.value })}
                    aria-label={`Vencimiento ${MESES[i]} dígito ${d}`}
                    style={{ ...selectFieldStyle, padding: "2px 4px", fontSize: "12px", width: 120 }}
                  />
                </td>
              ))}
              <td style={tdStyle}>
                <Button type="button" variant="ghost" onClick={() => rellenarFila(p)} title="Copia la fecha del dígito 0 a las celdas vacías">
                  Rellenar
                </Button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
