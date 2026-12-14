"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { apiFetch } from "@/lib/api";

type Tarea = { id: string; nivel: "alta" | "media" | "info"; titulo: string; detalle: string; enlace: string };

const colorNivel: Record<Tarea["nivel"], string> = {
  alta: "var(--color-error-text)",
  media: "#b45309",
  info: "var(--color-warm-gray)",
};

const etiquetaNivel: Record<Tarea["nivel"], string> = { alta: "Urgente", media: "Pendiente", info: "Aviso" };

/** Lista de tareas para mantener el sistema funcionando (GET /api/v1/tareas). */
export function TareasPanel({ titulo = "Tareas pendientes" }: { titulo?: string }) {
  const [tareas, setTareas] = useState<Tarea[] | null>(null);
  const [error, setError] = useState(false);

  useEffect(() => {
    apiFetch<{ tareas: Tarea[] }>("/api/v1/tareas")
      .then((r) => setTareas(r.tareas ?? []))
      .catch(() => setError(true));
  }, []);

  return (
    <section
      style={{
        background: "var(--color-pure-white)",
        borderRadius: "var(--radius-cards)",
        border: "1px solid var(--color-stone-border)",
        padding: "var(--spacing-16)",
        marginBottom: "var(--spacing-16)",
      }}
    >
      <h2 style={{ margin: "0 0 var(--spacing-12)", fontSize: "var(--text-body-lg)", fontWeight: "var(--font-weight-medium)" }}>
        {titulo}
        {tareas && tareas.length > 0 ? (
          <span style={{ marginLeft: 8, fontSize: "12px", color: "var(--color-warm-gray)" }}>({tareas.length})</span>
        ) : null}
      </h2>
      {error ? (
        <p style={{ margin: 0, color: "var(--color-error-text)" }}>No se pudieron cargar las tareas.</p>
      ) : tareas === null ? (
        <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>Cargando…</p>
      ) : tareas.length === 0 ? (
        <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>Todo en orden: no hay tareas pendientes.</p>
      ) : (
        <ul style={{ listStyle: "none", margin: 0, padding: 0, display: "flex", flexDirection: "column", gap: 10 }}>
          {tareas.map((t) => (
            <li
              key={t.id}
              style={{
                borderLeft: `3px solid ${colorNivel[t.nivel] ?? colorNivel.info}`,
                paddingLeft: 10,
                display: "flex",
                justifyContent: "space-between",
                gap: 12,
                alignItems: "flex-start",
              }}
            >
              <div>
                <div style={{ fontSize: "var(--text-body)", fontWeight: "var(--font-weight-medium)" }}>
                  <span style={{ fontSize: "11px", color: colorNivel[t.nivel], marginRight: 6, textTransform: "uppercase" }}>
                    {etiquetaNivel[t.nivel] ?? t.nivel}
                  </span>
                  {t.titulo}
                </div>
                {t.detalle ? (
                  <div style={{ fontSize: "13px", color: "var(--color-warm-gray)", marginTop: 2 }}>{t.detalle}</div>
                ) : null}
              </div>
              {t.enlace ? (
                <Link href={t.enlace} style={{ color: "var(--color-cyan-edge)", fontSize: "13px", whiteSpace: "nowrap" }}>
                  Resolver →
                </Link>
              ) : null}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
