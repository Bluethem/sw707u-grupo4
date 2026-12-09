"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Button, Card } from "@/components/ui";
import { ModalShell } from "@/components/admin/ModalShell";
import { selectFieldStyle, tdStyle, thStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";
import {
  ESTADO_DESARROLLADOR_LABEL,
  type AprobacionDesarrollador,
  type EstadoSolicitudDesarrollador,
  type SolicitudDesarrollador,
} from "@/lib/solicitudes-desarrollador";

const chip = (fondo: string, texto: string): React.CSSProperties => ({
  display: "inline-block",
  padding: "2px 10px",
  borderRadius: "var(--radius-buttons)",
  fontSize: "12px",
  fontWeight: "var(--font-weight-medium)",
  background: fondo,
  color: texto,
  whiteSpace: "nowrap",
});

const CHIP_ESTADO: Record<EstadoSolicitudDesarrollador, React.CSSProperties> = {
  pendiente: chip("var(--color-warning-bg)", "var(--color-warning-text)"),
  aprobada: chip("var(--color-sky-wash)", "var(--color-cyan-edge)"),
  rechazada: chip("var(--color-error-bg)", "var(--color-error-text)"),
};

function fecha(iso?: string | null): string {
  if (!iso) return "—";
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? "—"
    : d.toLocaleString("es-PE", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });
}

export function SolicitudesDesarrolladorPanel() {
  const router = useRouter();
  const [items, setItems] = useState<SolicitudDesarrollador[]>([]);
  const [filtro, setFiltro] = useState<"" | EstadoSolicitudDesarrollador>("pendiente");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | undefined>();
  const [aprobar, setAprobar] = useState<SolicitudDesarrollador | null>(null);
  const [rechazar, setRechazar] = useState<SolicitudDesarrollador | null>(null);
  const [motivo, setMotivo] = useState("");
  const [aprobada, setAprobada] = useState<AprobacionDesarrollador | null>(null);
  const [guardando, setGuardando] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError(undefined);
    try {
      const query = filtro ? `?estado=${filtro}` : "";
      const lista = await apiFetch<SolicitudDesarrollador[]>(`/api/v1/solicitudes-desarrollador${query}`);
      setItems(Array.isArray(lista) ? lista : []);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        router.replace("/login");
        return;
      }
      setError(e instanceof Error ? e.message : "No se pudieron cargar las solicitudes");
    } finally {
      setLoading(false);
    }
  }, [filtro, router]);

  useEffect(() => {
    void load();
  }, [load]);

  async function confirmarAprobar() {
    if (!aprobar) return;
    setGuardando(true);
    setError(undefined);
    try {
      const data = await apiFetch<AprobacionDesarrollador>(
        `/api/v1/solicitudes-desarrollador/${aprobar.id}/aprobar`,
        { method: "POST" },
      );
      setAprobar(null);
      setAprobada(data);
      void load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo aprobar la solicitud");
    } finally {
      setGuardando(false);
    }
  }

  async function confirmarRechazar() {
    if (!rechazar) return;
    setGuardando(true);
    setError(undefined);
    try {
      await apiFetch(`/api/v1/solicitudes-desarrollador/${rechazar.id}/rechazar`, {
        method: "POST",
        body: { motivo },
      });
      setRechazar(null);
      setMotivo("");
      void load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo rechazar la solicitud");
    } finally {
      setGuardando(false);
    }
  }

  return (
    <>
      <div
        style={{
          display: "flex",
          flexWrap: "wrap",
          alignItems: "center",
          justifyContent: "space-between",
          gap: "var(--spacing-12)",
          marginBottom: "var(--spacing-16)",
        }}
      >
        <div>
          <h1
            style={{
              margin: 0,
              fontSize: "var(--text-subheading)",
              fontFamily: "var(--font-family-display)",
              fontWeight: "var(--font-weight-regular)",
            }}
          >
            Solicitudes de equipo
          </h1>
          <p style={{ margin: "4px 0 0", color: "var(--color-warm-gray)" }}>
            Personas que piden acceso como desarrollador a tu empresa.
          </p>
        </div>
        <label style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)" }}>
          <span style={{ fontSize: "12px", color: "var(--color-warm-gray)", fontWeight: "var(--font-weight-medium)" }}>
            Estado
          </span>
          <select
            value={filtro}
            onChange={(e) => setFiltro(e.target.value as "" | EstadoSolicitudDesarrollador)}
            style={selectFieldStyle}
          >
            <option value="pendiente">Pendientes</option>
            <option value="">Todas</option>
            <option value="aprobada">Aprobadas</option>
            <option value="rechazada">Rechazadas</option>
          </select>
        </label>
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
          <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>
            {filtro === "pendiente" ? "No hay solicitudes pendientes." : "No hay solicitudes para este filtro."}
          </p>
        ) : (
          <div style={{ overflowX: "auto" }}>
            <table style={{ width: "100%", borderCollapse: "collapse" }}>
              <thead>
                <tr>
                  <th style={thStyle}>Desarrollador</th>
                  <th style={thStyle}>Solicitud</th>
                  <th style={thStyle}>Estado</th>
                  <th style={thStyle}>Acciones</th>
                </tr>
              </thead>
              <tbody>
                {items.map((solicitud) => (
                  <tr key={solicitud.id}>
                    <td style={tdStyle}>
                      <div>{solicitud.nombre}</div>
                      <div style={{ fontSize: "12px", color: "var(--color-warm-gray)" }}>{solicitud.email}</div>
                    </td>
                    <td style={tdStyle}>{fecha(solicitud.creado_en)}</td>
                    <td style={tdStyle}>
                      <span style={CHIP_ESTADO[solicitud.estado]}>{ESTADO_DESARROLLADOR_LABEL[solicitud.estado]}</span>
                      {solicitud.estado === "rechazada" && solicitud.motivo_rechazo ? (
                        <div style={{ fontSize: "12px", color: "var(--color-warm-gray)", marginTop: 4 }}>
                          {solicitud.motivo_rechazo}
                        </div>
                      ) : null}
                    </td>
                    <td style={tdStyle}>
                      {solicitud.estado === "pendiente" ? (
                        <div style={{ display: "flex", gap: "var(--spacing-4)", flexWrap: "wrap" }}>
                          <Button type="button" style={{ padding: "4px 10px" }} onClick={() => setAprobar(solicitud)}>
                            Aprobar
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            style={{ padding: "4px 10px" }}
                            onClick={() => {
                              setRechazar(solicitud);
                              setMotivo("");
                            }}
                          >
                            Rechazar
                          </Button>
                        </div>
                      ) : (
                        <span style={{ color: "var(--color-warm-gray)", fontSize: "12px" }}>—</span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <ModalShell open={aprobar !== null} title="Aprobar desarrollador" onClose={() => setAprobar(null)}>
        <p style={{ margin: "0 0 var(--spacing-12)" }}>
          Se creará un usuario <strong>desarrollador</strong> para{" "}
          <strong>{aprobar?.nombre}</strong> ({aprobar?.email}). Podrá gestionar API keys, no caja ni usuarios.
        </p>
        <div style={{ display: "flex", justifyContent: "flex-end", gap: "var(--spacing-8)" }}>
          <Button type="button" variant="ghost" onClick={() => setAprobar(null)} disabled={guardando}>
            Cancelar
          </Button>
          <Button type="button" onClick={() => void confirmarAprobar()} disabled={guardando}>
            {guardando ? "Aprobando…" : "Aprobar acceso"}
          </Button>
        </div>
      </ModalShell>

      <ModalShell open={rechazar !== null} title="Rechazar solicitud" onClose={() => setRechazar(null)}>
        <p style={{ margin: "0 0 var(--spacing-8)" }}>
          Indica el motivo. Se enviará al correo del desarrollador si el correo está configurado.
        </p>
        <textarea
          value={motivo}
          onChange={(e) => setMotivo(e.target.value)}
          rows={3}
          placeholder="Ej. no pertenece al equipo, datos incompletos…"
          style={{
            width: "100%",
            padding: "8px 12px",
            borderRadius: "var(--radius-inputs)",
            border: "1px solid var(--color-stone-muted)",
            fontFamily: "var(--font-family-body)",
            fontSize: "var(--text-body)",
            resize: "vertical",
          }}
        />
        <div style={{ display: "flex", justifyContent: "flex-end", gap: "var(--spacing-8)", marginTop: "var(--spacing-12)" }}>
          <Button type="button" variant="ghost" onClick={() => setRechazar(null)} disabled={guardando}>
            Cancelar
          </Button>
          <Button type="button" onClick={() => void confirmarRechazar()} disabled={guardando}>
            {guardando ? "Rechazando…" : "Rechazar"}
          </Button>
        </div>
      </ModalShell>

      <ModalShell
        open={aprobada !== null}
        title="Desarrollador aprobado"
        onClose={() => setAprobada(null)}
        maxWidth={560}
      >
        {aprobada ? (
          <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-12)" }}>
            <p style={{ margin: 0 }}>
              Se creó el usuario <strong>{aprobada.usuario.email}</strong> con rol desarrollador.
            </p>
            <div>
              <p style={{ margin: "0 0 var(--spacing-4)", fontSize: "12px", color: "var(--color-warm-gray)" }}>
                Contraseña temporal (se muestra una sola vez)
              </p>
              <div style={{ display: "flex", gap: "var(--spacing-8)", alignItems: "center", flexWrap: "wrap" }}>
                <code
                  style={{
                    padding: "6px 10px",
                    background: "var(--color-stone-canvas)",
                    borderRadius: "var(--radius-inputs)",
                    wordBreak: "break-all",
                  }}
                >
                  {aprobada.password_temporal}
                </code>
                <Button
                  type="button"
                  variant="ghost"
                  style={{ padding: "4px 10px" }}
                  onClick={() => void navigator.clipboard?.writeText(aprobada.password_temporal)}
                >
                  Copiar
                </Button>
              </div>
            </div>
            <p style={{ margin: 0, fontSize: "13px", color: "var(--color-warm-gray)" }}>
              Si el correo está configurado, también recibirá una invitación para crear su propia contraseña.
            </p>
            <div style={{ display: "flex", justifyContent: "flex-end" }}>
              <Button type="button" onClick={() => setAprobada(null)}>
                Cerrar
              </Button>
            </div>
          </div>
        ) : null}
      </ModalShell>
    </>
  );
}
