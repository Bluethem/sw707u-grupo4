"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Card } from "@/components/ui";
import { tdStyle, thStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";
import type { ConsumoResponse, UsoDia } from "@/lib/api-keys";

const VACIO: UsoDia = { requests: 0, "2xx": 0, "4xx": 0, "5xx": 0, "429": 0 };

function tarjeta(label: string, valor: number, detalle?: string) {
  return (
    <Card style={{ padding: "var(--spacing-16)", boxShadow: "none", minWidth: 160, flex: "1 1 160px" }}>
      <p style={{ margin: 0, fontSize: "12px", color: "var(--color-warm-gray)", textTransform: "uppercase", letterSpacing: "0.06em" }}>
        {label}
      </p>
      <p
        style={{
          margin: "var(--spacing-4) 0 0",
          fontSize: "var(--text-subheading)",
          fontFamily: "var(--font-family-display)",
        }}
      >
        {valor.toLocaleString("es-PE")}
      </p>
      {detalle ? <p style={{ margin: 0, fontSize: "12px", color: "var(--color-warm-gray)" }}>{detalle}</p> : null}
    </Card>
  );
}

function colorBarra(pct: number): string {
  if (pct >= 100) return "var(--color-error-text)";
  if (pct >= 80) return "var(--color-warning-text)";
  return "var(--color-cyan-signal)";
}

export function UsagePanel() {
  const router = useRouter();
  const [data, setData] = useState<ConsumoResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | undefined>();

  const load = useCallback(async () => {
    setLoading(true);
    setError(undefined);
    try {
      setData(await apiFetch<ConsumoResponse>("/api/v1/developers/usage"));
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        router.replace("/login");
        return;
      }
      setError(e instanceof Error ? e.message : "No se pudo cargar el consumo");
    } finally {
      setLoading(false);
    }
  }, [router]);

  useEffect(() => {
    void load();
  }, [load]);

  const keys = data?.keys ?? [];
  const total = keys.reduce<UsoDia>(
    (acc, key) => ({
      requests: acc.requests + key.uso.requests,
      "2xx": acc["2xx"] + key.uso["2xx"],
      "4xx": acc["4xx"] + key.uso["4xx"],
      "5xx": acc["5xx"] + key.uso["5xx"],
      "429": acc["429"] + key.uso["429"],
    }),
    { ...VACIO },
  );

  return (
    <>
      <div style={{ marginBottom: "var(--spacing-16)" }}>
        <h1
          style={{
            margin: 0,
            fontSize: "var(--text-subheading)",
            fontFamily: "var(--font-family-display)",
            fontWeight: "var(--font-weight-regular)",
          }}
        >
          Consumo
        </h1>
        <p style={{ margin: "4px 0 0", color: "var(--color-warm-gray)" }}>
          {data ? `Actividad del ${data.fecha} (UTC).` : "Actividad diaria de tus API keys."}
        </p>
      </div>

      {error ? (
        <p role="alert" style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)" }}>
          {error}
        </p>
      ) : null}

      {loading ? (
        <p style={{ color: "var(--color-warm-gray)" }}>Cargando…</p>
      ) : (
        <>
          <div style={{ display: "flex", flexWrap: "wrap", gap: "var(--spacing-12)", marginBottom: "var(--spacing-24)" }}>
            {tarjeta("Requests", total.requests)}
            {tarjeta("2xx", total["2xx"])}
            {tarjeta("Errores 4xx", total["4xx"])}
            {tarjeta("Errores 5xx", total["5xx"], `${total["429"]} por límite`)}
            {tarjeta("Comprobantes", data?.empresa.comprobantes_emitidos ?? 0, "Empresa, hoy")}
            {tarjeta("Envíos SUNAT", data?.empresa.envios_sunat ?? 0, "Encolados, hoy")}
          </div>

          <Card style={{ padding: "var(--spacing-16)", boxShadow: "none" }}>
            {keys.length === 0 ? (
              <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>Aún no hay API keys registradas.</p>
            ) : (
              <div style={{ overflowX: "auto" }}>
                <table style={{ width: "100%", borderCollapse: "collapse" }}>
                  <thead>
                    <tr>
                      <th style={thStyle}>Key</th>
                      <th style={thStyle}>Cuota diaria</th>
                      <th style={thStyle}>Requests</th>
                      <th style={thStyle}>2xx</th>
                      <th style={thStyle}>4xx</th>
                      <th style={thStyle}>5xx</th>
                      <th style={thStyle}>429</th>
                    </tr>
                  </thead>
                  <tbody>
                    {keys.map((key) => {
                      const pct = key.daily_request_limit > 0
                        ? Math.min(100, Math.round((key.uso.requests / key.daily_request_limit) * 100))
                        : 0;
                      return (
                        <tr key={key.id}>
                          <td style={tdStyle}>
                            <div style={{ fontWeight: "var(--font-weight-medium)" }}>{key.nombre || key.key_prefix}</div>
                            <div style={{ fontSize: "12px", color: "var(--color-warm-gray)" }}>{key.key_prefix}…</div>
                          </td>
                          <td style={{ ...tdStyle, minWidth: 180 }}>
                            <div style={{ display: "flex", justifyContent: "space-between", gap: "var(--spacing-8)" }}>
                              <span>
                                {key.uso.requests}/{key.daily_request_limit}
                              </span>
                              <span style={{ color: colorBarra(pct) }}>{pct}%</span>
                            </div>
                            <div
                              style={{
                                height: 6,
                                marginTop: 6,
                                borderRadius: 9999,
                                background: "var(--color-stone-border)",
                                overflow: "hidden",
                              }}
                            >
                              <div style={{ width: `${pct}%`, height: "100%", background: colorBarra(pct) }} />
                            </div>
                          </td>
                          <td style={tdStyle}>{key.uso.requests}</td>
                          <td style={tdStyle}>{key.uso["2xx"]}</td>
                          <td style={tdStyle}>{key.uso["4xx"]}</td>
                          <td style={tdStyle}>{key.uso["5xx"]}</td>
                          <td style={tdStyle}>{key.uso["429"]}</td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </>
      )}
    </>
  );
}
