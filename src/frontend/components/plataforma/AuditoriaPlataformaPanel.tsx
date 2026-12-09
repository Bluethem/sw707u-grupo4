"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Card } from "@/components/ui";
import { tdStyle, thStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";
import type { AuditoriaPlataforma } from "@/lib/plataforma";

function fecha(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? "—"
    : d.toLocaleString("es-PE", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });
}

const ACCION_LABEL: Record<string, string> = {
  "solicitud.aprobar_empresa": "Aprobó empresa",
  "solicitud.rechazar_empresa": "Rechazó empresa",
  "solicitud.aprobar_desarrollador": "Aprobó desarrollador",
  "solicitud.rechazar_desarrollador": "Rechazó desarrollador",
  "empresa.actualizar": "Actualizó empresa",
  "usuario.actualizar": "Actualizó usuario",
  "usuario.reset_password": "Reseteó contraseña",
};

export function AuditoriaPlataformaPanel() {
  const router = useRouter();
  const [items, setItems] = useState<AuditoriaPlataforma[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | undefined>();

  useEffect(() => {
    apiFetch<AuditoriaPlataforma[]>("/api/v1/plataforma/auditoria?limit=100")
      .then((lista) => setItems(Array.isArray(lista) ? lista : []))
      .catch((e) => {
        if (e instanceof ApiError && e.status === 401) router.replace("/login");
        else setError(e instanceof Error ? e.message : "No se pudo cargar la auditoría");
      })
      .finally(() => setLoading(false));
  }, [router]);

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
          Auditoría de plataforma
        </h1>
        <p style={{ margin: "4px 0 0", color: "var(--color-warm-gray)" }}>
          Acciones del superadmin sobre empresas, usuarios y solicitudes.
        </p>
      </div>

      {error ? (
        <p role="alert" style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)" }}>
          {error}
        </p>
      ) : null}

      <Card style={{ padding: "var(--spacing-16)", boxShadow: "none" }}>
        {loading ? (
          <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>Cargando…</p>
        ) : items.length === 0 ? (
          <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>Aún no hay acciones registradas.</p>
        ) : (
          <div style={{ overflowX: "auto" }}>
            <table style={{ width: "100%", borderCollapse: "collapse" }}>
              <thead>
                <tr>
                  <th style={thStyle}>Fecha</th>
                  <th style={thStyle}>Actor</th>
                  <th style={thStyle}>Acción</th>
                  <th style={thStyle}>Entidad</th>
                  <th style={thStyle}>Detalle</th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr key={item.id}>
                    <td style={tdStyle}>{fecha(item.creado_en)}</td>
                    <td style={tdStyle}>{item.actor_email || item.actor_id}</td>
                    <td style={tdStyle}>{ACCION_LABEL[item.accion] ?? item.accion}</td>
                    <td style={tdStyle}>
                      {item.entidad}
                      {item.entidad_id ? <span style={{ color: "var(--color-warm-gray)" }}> · {item.entidad_id}</span> : null}
                    </td>
                    <td style={{ ...tdStyle, maxWidth: 320, fontSize: "12px", color: "var(--color-warm-gray)" }}>
                      {item.detalle && Object.keys(item.detalle).length > 0 ? JSON.stringify(item.detalle) : "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </>
  );
}
