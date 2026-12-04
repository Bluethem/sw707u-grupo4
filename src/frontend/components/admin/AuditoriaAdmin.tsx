"use client";

import { useCallback, useEffect, useState } from "react";
import { Button, Card, Input } from "@/components/ui";
import { ApiError, apiFetch } from "@/lib/api";
import { ACCIONES, NOMBRE_ACCION, describirEvento, esSensible, type Bitacora } from "@/lib/auditoria";
import { selectFieldStyle, tdStyle, thStyle } from "./table-styles";

const POR_PAGINA = 25;

const chip = (sensible: boolean): React.CSSProperties => ({
  display: "inline-block",
  padding: "2px 10px",
  borderRadius: "999px",
  fontSize: "13px",
  whiteSpace: "nowrap",
  background: sensible ? "var(--color-warning-bg)" : "var(--color-stone-border)",
  color: sensible ? "var(--color-warning-text)" : "var(--color-soot)",
});

const labelTextStyle: React.CSSProperties = {
  fontSize: "var(--text-body)",
  color: "var(--color-warm-gray)",
  fontWeight: "var(--font-weight-medium)",
};

const fechaHora = new Intl.DateTimeFormat("es-PE", {
  dateStyle: "short",
  timeStyle: "medium",
  timeZone: "America/Lima",
});

export function AuditoriaAdmin() {
  const [accion, setAccion] = useState("");
  const [desde, setDesde] = useState("");
  const [hasta, setHasta] = useState("");
  const [pagina, setPagina] = useState(0);
  const [datos, setDatos] = useState<Bitacora | null>(null);
  const [error, setError] = useState<string | undefined>();
  const [cargando, setCargando] = useState(false);

  const cargar = useCallback(async () => {
    setCargando(true);
    setError(undefined);
    const q = new URLSearchParams({ limit: String(POR_PAGINA), offset: String(pagina * POR_PAGINA) });
    if (accion) q.set("accion", accion);
    if (desde) q.set("desde", desde);
    if (hasta) q.set("hasta", hasta);
    try {
      setDatos(await apiFetch<Bitacora>(`/api/v1/auditoria?${q}`));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "No se pudo cargar la bitácora.");
    } finally {
      setCargando(false);
    }
  }, [accion, desde, hasta, pagina]);

  useEffect(() => {
    void cargar();
  }, [cargar]);

  function filtrar(f: () => void) {
    f();
    setPagina(0);
  }

  const total = datos?.total ?? 0;
  const primero = total === 0 ? 0 : pagina * POR_PAGINA + 1;
  const ultimo = Math.min(total, (pagina + 1) * POR_PAGINA);
  const hayFiltros = accion || desde || hasta;

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-16)" }}>
      <div>
        <h1
          style={{
            margin: 0,
            fontSize: "var(--text-subheading)",
            fontFamily: "var(--font-family-display)",
            fontWeight: "var(--font-weight-regular)",
          }}
        >
          Auditoría
        </h1>
        <p style={{ margin: 0, fontSize: "13px", color: "var(--color-warm-gray)" }}>
          Quién hizo qué y cuándo: inicios de sesión, usuarios, contraseñas y datos de la empresa. Solo lectura.
        </p>
      </div>

      <Card>
        <div style={{ display: "flex", flexWrap: "wrap", gap: "var(--spacing-12)", alignItems: "flex-end" }}>
          <label style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)", minWidth: "220px" }}>
            <span style={labelTextStyle}>Acción</span>
            <select value={accion} onChange={(e) => filtrar(() => setAccion(e.target.value))} style={selectFieldStyle}>
              <option value="">Todas</option>
              {ACCIONES.map((a) => (
                <option key={a.valor} value={a.valor}>
                  {a.nombre}
                </option>
              ))}
            </select>
          </label>
          <div style={{ width: "170px" }}>
            <Input label="Desde" type="date" value={desde} onChange={(e) => filtrar(() => setDesde(e.target.value))} />
          </div>
          <div style={{ width: "170px" }}>
            <Input label="Hasta" type="date" value={hasta} onChange={(e) => filtrar(() => setHasta(e.target.value))} />
          </div>
          <Button
            type="button"
            variant="ghost"
            disabled={!hayFiltros}
            onClick={() =>
              filtrar(() => {
                setAccion("");
                setDesde("");
                setHasta("");
              })
            }
          >
            Limpiar filtros
          </Button>
        </div>

        {error ? (
          <p role="alert" style={{ color: "var(--color-error-text)" }}>
            {error}
          </p>
        ) : null}

        <div style={{ overflowX: "auto", marginTop: "var(--spacing-16)" }}>
          <table style={{ width: "100%", borderCollapse: "collapse" }}>
            <thead>
              <tr>
                <th style={thStyle}>Fecha y hora</th>
                <th style={thStyle}>Quién</th>
                <th style={thStyle}>Acción</th>
                <th style={thStyle}>Qué pasó</th>
              </tr>
            </thead>
            <tbody>
              {datos?.items.map((e) => (
                <tr key={e.id}>
                  <td style={{ ...tdStyle, whiteSpace: "nowrap" }}>{fechaHora.format(new Date(e.creado_en))}</td>
                  <td style={tdStyle}>
                    {e.actor.id ? (
                      <>
                        <div>{e.actor.nombre || e.actor.email}</div>
                        <div style={{ fontSize: "13px", color: "var(--color-warm-gray)" }}>{e.actor.email}</div>
                      </>
                    ) : (
                      <span style={{ color: "var(--color-warm-gray)" }}>Sistema</span>
                    )}
                  </td>
                  <td style={tdStyle}>
                    <span style={chip(esSensible(e.accion))}>{NOMBRE_ACCION[e.accion] ?? e.accion}</span>
                  </td>
                  <td style={tdStyle}>{describirEvento(e)}</td>
                </tr>
              ))}
              {datos && datos.items.length === 0 ? (
                <tr>
                  <td style={{ ...tdStyle, color: "var(--color-warm-gray)" }} colSpan={4}>
                    {hayFiltros ? "No hay eventos con esos filtros." : "Todavía no hay eventos registrados."}
                  </td>
                </tr>
              ) : null}
            </tbody>
          </table>
        </div>

        <div
          style={{
            display: "flex",
            justifyContent: "space-between",
            alignItems: "center",
            marginTop: "var(--spacing-12)",
            gap: "var(--spacing-8)",
            flexWrap: "wrap",
          }}
        >
          <span style={{ fontSize: "13px", color: "var(--color-warm-gray)" }}>
            {cargando ? "Cargando…" : `Mostrando ${primero}–${ultimo} de ${total}`}
          </span>
          <div style={{ display: "flex", gap: "var(--spacing-8)" }}>
            <Button type="button" variant="ghost" disabled={cargando || pagina === 0} onClick={() => setPagina((p) => p - 1)}>
              Más recientes
            </Button>
            <Button type="button" variant="ghost" disabled={cargando || ultimo >= total} onClick={() => setPagina((p) => p + 1)}>
              Anteriores
            </Button>
          </div>
        </div>
      </Card>
    </div>
  );
}
