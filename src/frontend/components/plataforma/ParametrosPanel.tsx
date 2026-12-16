"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Button, Card } from "@/components/ui";
import { tdStyle, thStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";

type Parametro = {
  clave: string;
  valor: string;
  tipo: "entero" | "decimal";
  minimo?: string;
  maximo?: string;
  grupo: string;
  descripcion: string;
  actualizado_en: string;
};

function fecha(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "—" : d.toLocaleString("es-PE", { dateStyle: "short", timeStyle: "short" });
}

export function ParametrosPanel() {
  const router = useRouter();
  const [items, setItems] = useState<Parametro[]>([]);
  const [borradores, setBorradores] = useState<Record<string, string>>({});
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | undefined>();
  const [aviso, setAviso] = useState<string | undefined>();
  const [guardando, setGuardando] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const lista = await apiFetch<Parametro[]>("/api/v1/plataforma/parametros");
      setItems(Array.isArray(lista) ? lista : []);
      setBorradores({});
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        router.replace("/login");
        return;
      }
      setError(e instanceof Error ? e.message : "No se pudieron cargar los parámetros");
    } finally {
      setLoading(false);
    }
  }, [router]);

  useEffect(() => {
    void load();
  }, [load]);

  async function guardar(p: Parametro) {
    const valor = borradores[p.clave];
    if (valor === undefined || valor === p.valor) return;
    setGuardando(p.clave);
    setError(undefined);
    setAviso(undefined);
    try {
      await apiFetch(`/api/v1/plataforma/parametros/${encodeURIComponent(p.clave)}`, { method: "PATCH", body: { valor } });
      setAviso(`Parámetro actualizado: ${p.descripcion}`);
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo guardar el parámetro");
    } finally {
      setGuardando(null);
    }
  }

  const grupos = Array.from(new Set(items.map((p) => p.grupo)));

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
          Parámetros de plataforma
        </h1>
        <p style={{ margin: "4px 0 0", color: "var(--color-warm-gray)" }}>
          Valores que aplican a todas las empresas. Cada cambio queda en la auditoría. Los límites de las APIs de
          consulta RUC se ajustan en Consulta RUC y el límite de cajeros de cada empresa en Empresas.
        </p>
      </div>
      {error ? (
        <p role="alert" style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)" }}>
          {error}
        </p>
      ) : null}
      {aviso ? <p style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-cyan-edge)" }}>{aviso}</p> : null}
      {loading ? (
        <p style={{ color: "var(--color-warm-gray)" }}>Cargando…</p>
      ) : (
        grupos.map((grupo) => (
          <Card key={grupo} style={{ padding: "var(--spacing-16)", boxShadow: "none", marginBottom: "var(--spacing-16)" }}>
            <h2 style={{ margin: "0 0 var(--spacing-8)", fontSize: 16 }}>{grupo}</h2>
            <table style={{ width: "100%", borderCollapse: "collapse" }}>
              <thead>
                <tr>
                  <th style={thStyle}>Parámetro</th>
                  <th style={thStyle}>Valor</th>
                  <th style={thStyle}>Rango</th>
                  <th style={thStyle}>Actualizado</th>
                  <th style={thStyle} />
                </tr>
              </thead>
              <tbody>
                {items
                  .filter((p) => p.grupo === grupo)
                  .map((p) => {
                    const valor = borradores[p.clave] ?? p.valor;
                    return (
                      <tr key={p.clave}>
                        <td style={tdStyle}>
                          <div>{p.descripcion}</div>
                          <code style={{ fontSize: 11, color: "var(--color-warm-gray)" }}>{p.clave}</code>
                        </td>
                        <td style={tdStyle}>
                          <input
                            type="number"
                            step={p.tipo === "entero" ? 1 : "0.01"}
                            value={valor}
                            onChange={(e) => setBorradores({ ...borradores, [p.clave]: e.target.value })}
                            onKeyDown={(e) => {
                              if (e.key === "Enter") void guardar(p);
                            }}
                            style={{ width: 120, padding: "4px 6px", font: "inherit", border: "1px solid var(--color-stone-border)", borderRadius: 6 }}
                          />
                        </td>
                        <td style={{ ...tdStyle, color: "var(--color-warm-gray)", fontSize: 12 }}>
                          {p.minimo ?? "—"} a {p.maximo ?? "—"}
                        </td>
                        <td style={{ ...tdStyle, color: "var(--color-warm-gray)", fontSize: 12 }}>{fecha(p.actualizado_en)}</td>
                        <td style={tdStyle}>
                          <Button
                            type="button"
                            style={{ padding: "4px 10px" }}
                            disabled={guardando === p.clave || valor === p.valor}
                            onClick={() => void guardar(p)}
                          >
                            Guardar
                          </Button>
                        </td>
                      </tr>
                    );
                  })}
              </tbody>
            </table>
          </Card>
        ))
      )}
    </>
  );
}
