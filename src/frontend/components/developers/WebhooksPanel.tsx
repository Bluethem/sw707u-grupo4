"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Button, Card, Input } from "@/components/ui";
import { selectFieldStyle, tdStyle, thStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";
import type { APIKeyItem } from "@/lib/api-keys";
import {
  ENTREGA_LABEL,
  WEBHOOK_EVENTOS,
  type EntregaWebhook,
  type WebhookConfig,
  type WebhookEvento,
} from "@/lib/webhooks";

function fecha(iso?: string | null): string {
  if (!iso) return "—";
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? "—"
    : d.toLocaleString("es-PE", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });
}

const chip = (fondo: string, texto: string): React.CSSProperties => ({
  display: "inline-block",
  padding: "2px 10px",
  borderRadius: "var(--radius-buttons)",
  fontSize: "12px",
  background: fondo,
  color: texto,
  whiteSpace: "nowrap",
});

export function WebhooksPanel() {
  const router = useRouter();
  const [keys, setKeys] = useState<APIKeyItem[]>([]);
  const [selected, setSelected] = useState("");
  const [url, setUrl] = useState("");
  const [events, setEvents] = useState<WebhookEvento[]>([]);
  const [activo, setActivo] = useState(false);
  const [secret, setSecret] = useState<string | null>(null);
  const [entregas, setEntregas] = useState<EntregaWebhook[]>([]);
  const [loading, setLoading] = useState(true);
  const [guardando, setGuardando] = useState(false);
  const [error, setError] = useState<string | undefined>();
  const [aviso, setAviso] = useState<string | undefined>();

  useEffect(() => {
    apiFetch<APIKeyItem[]>("/api/v1/api-keys")
      .then((lista) => {
        const activas = (Array.isArray(lista) ? lista : []).filter((key) => key.activo);
        setKeys(activas);
        if (activas.length > 0) setSelected(activas[0].id);
      })
      .catch((e) => {
        if (e instanceof ApiError && e.status === 401) router.replace("/login");
        else setError(e instanceof Error ? e.message : "No se pudieron cargar las API keys");
      })
      .finally(() => setLoading(false));
  }, [router]);

  const cargar = useCallback(async (keyID: string) => {
    setError(undefined);
    try {
      const cfg = await apiFetch<WebhookConfig>(`/api/v1/api-keys/${keyID}/webhook`);
      setUrl(cfg.url ?? "");
      setEvents((cfg.events ?? []) as WebhookEvento[]);
      setActivo(Boolean(cfg.activo));
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) {
        setUrl("");
        setEvents([]);
        setActivo(false);
      } else {
        setError(e instanceof Error ? e.message : "No se pudo cargar el webhook");
      }
    }
    try {
      const lista = await apiFetch<EntregaWebhook[]>(`/api/v1/api-keys/${keyID}/webhook/deliveries`);
      setEntregas(Array.isArray(lista) ? lista : []);
    } catch {
      setEntregas([]);
    }
  }, []);

  useEffect(() => {
    if (selected) {
      setSecret(null);
      setAviso(undefined);
      void cargar(selected);
    }
  }, [selected, cargar]);

  function alternarEvento(evento: WebhookEvento, marcado: boolean) {
    setEvents((actual) => (marcado ? [...actual, evento] : actual.filter((e) => e !== evento)));
  }

  async function guardar(rotarSecret = false) {
    if (!selected) return;
    setGuardando(true);
    setError(undefined);
    setAviso(undefined);
    try {
      const data = await apiFetch<WebhookConfig & { secret?: string }>(
        `/api/v1/api-keys/${selected}/webhook`,
        { method: "PUT", body: { url: url.trim(), events, activo, rotar_secret: rotarSecret } },
      );
      if (data.secret) setSecret(data.secret);
      setAviso(rotarSecret ? "Secreto rotado. Guárdalo: no se volverá a mostrar." : "Webhook guardado.");
      void cargar(selected);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo guardar el webhook");
    } finally {
      setGuardando(false);
    }
  }

  async function probar() {
    if (!selected) return;
    setGuardando(true);
    setError(undefined);
    try {
      await apiFetch(`/api/v1/api-keys/${selected}/webhook/probar`, { method: "POST" });
      setAviso("Entrega de prueba encolada.");
      void cargar(selected);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo probar el webhook");
    } finally {
      setGuardando(false);
    }
  }

  async function eliminar() {
    if (!selected) return;
    setGuardando(true);
    setError(undefined);
    try {
      await apiFetch(`/api/v1/api-keys/${selected}/webhook`, { method: "DELETE" });
      setUrl("");
      setEvents([]);
      setActivo(false);
      setSecret(null);
      setAviso("Webhook eliminado.");
      void cargar(selected);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo eliminar el webhook");
    } finally {
      setGuardando(false);
    }
  }

  if (loading) return <p style={{ color: "var(--color-warm-gray)" }}>Cargando…</p>;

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
          Webhooks
        </h1>
        <p style={{ margin: "4px 0 0", color: "var(--color-warm-gray)" }}>
          Recibe eventos de comprobantes en tu endpoint, firmados con HMAC-SHA256.
        </p>
      </div>

      {keys.length === 0 ? (
        <Card style={{ boxShadow: "none" }}>
          <p style={{ margin: 0 }}>Crea una API key antes de configurar webhooks.</p>
        </Card>
      ) : (
        <>
          <Card style={{ padding: "var(--spacing-16)", boxShadow: "none", marginBottom: "var(--spacing-16)" }}>
            <label style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)", marginBottom: "var(--spacing-12)", maxWidth: 360 }}>
              <span style={{ fontSize: "12px", color: "var(--color-warm-gray)", fontWeight: "var(--font-weight-medium)" }}>
                API key
              </span>
              <select value={selected} onChange={(e) => setSelected(e.target.value)} style={selectFieldStyle}>
                {keys.map((key) => (
                  <option key={key.id} value={key.id}>
                    {key.nombre || key.key_prefix} ({key.key_prefix}…)
                  </option>
                ))}
              </select>
            </label>

            <Input
              label="URL del webhook"
              placeholder="https://tu-ecommerce.com/webhooks/flowfacture"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
            />
            <p style={{ margin: "4px 0 var(--spacing-12)", fontSize: "12px", color: "var(--color-warm-gray)" }}>
              Debe ser http/https público. No se permiten localhost ni IPs privadas.
            </p>

            <div style={{ marginBottom: "var(--spacing-12)" }}>
              <p style={{ margin: "0 0 var(--spacing-8)", fontSize: "12px", color: "var(--color-warm-gray)", fontWeight: "var(--font-weight-medium)" }}>
                Eventos
              </p>
              <div style={{ display: "grid", gap: "var(--spacing-8)" }}>
                {WEBHOOK_EVENTOS.map((evento) => (
                  <label key={evento.value} style={{ display: "flex", gap: "var(--spacing-8)", alignItems: "flex-start" }}>
                    <input
                      type="checkbox"
                      checked={events.includes(evento.value)}
                      onChange={(e) => alternarEvento(evento.value, e.target.checked)}
                      style={{ marginTop: 3 }}
                    />
                    <span>
                      <span style={{ display: "block", fontSize: "var(--text-body)" }}>{evento.label}</span>
                      <span style={{ display: "block", fontSize: "12px", color: "var(--color-warm-gray)" }}>{evento.description}</span>
                    </span>
                  </label>
                ))}
              </div>
            </div>

            <label style={{ display: "flex", alignItems: "center", gap: "var(--spacing-8)", marginBottom: "var(--spacing-12)" }}>
              <input type="checkbox" checked={activo} onChange={(e) => setActivo(e.target.checked)} />
              <span style={{ fontSize: "var(--text-body)" }}>Webhook activo</span>
            </label>

            {secret ? (
              <div style={{ background: "var(--color-sky-wash)", padding: "var(--spacing-12)", borderRadius: "var(--radius-cards)", marginBottom: "var(--spacing-12)" }}>
                <p style={{ margin: "0 0 var(--spacing-4)", fontSize: "12px" }}>Guarda este secreto: no se volverá a mostrar.</p>
                <div style={{ display: "flex", gap: "var(--spacing-8)", alignItems: "center", flexWrap: "wrap" }}>
                  <code style={{ wordBreak: "break-all" }}>{secret}</code>
                  <Button type="button" variant="ghost" style={{ padding: "2px 10px" }} onClick={() => void navigator.clipboard?.writeText(secret)}>
                    Copiar
                  </Button>
                </div>
              </div>
            ) : null}

            {error ? (
              <p role="alert" style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)" }}>{error}</p>
            ) : null}
            {aviso ? <p style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-cyan-edge)" }}>{aviso}</p> : null}

            <div style={{ display: "flex", gap: "var(--spacing-8)", flexWrap: "wrap" }}>
              <Button type="button" onClick={() => void guardar(false)} disabled={guardando}>
                {guardando ? "Guardando…" : "Guardar webhook"}
              </Button>
              <Button type="button" variant="ghost" onClick={() => void guardar(true)} disabled={guardando}>
                Rotar secreto
              </Button>
              <Button type="button" variant="ghost" onClick={() => void probar()} disabled={guardando || !url}>
                Probar webhook
              </Button>
              <Button type="button" variant="ghost" onClick={() => void eliminar()} disabled={guardando}>
                Eliminar
              </Button>
            </div>
          </Card>

          <Card style={{ padding: "var(--spacing-16)", boxShadow: "none" }}>
            <h2 style={{ margin: "0 0 var(--spacing-12)", fontSize: "var(--text-body-lg)", fontWeight: "var(--font-weight-medium)" }}>
              Últimas entregas
            </h2>
            {entregas.length === 0 ? (
              <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>Aún no hay entregas.</p>
            ) : (
              <div style={{ overflowX: "auto" }}>
                <table style={{ width: "100%", borderCollapse: "collapse" }}>
                  <thead>
                    <tr>
                      <th style={thStyle}>Evento</th>
                      <th style={thStyle}>Estado</th>
                      <th style={thStyle}>Intentos</th>
                      <th style={thStyle}>HTTP</th>
                      <th style={thStyle}>Fecha</th>
                      <th style={thStyle}>Error</th>
                    </tr>
                  </thead>
                  <tbody>
                    {entregas.map((entrega) => (
                      <tr key={entrega.id}>
                        <td style={tdStyle}>{entrega.evento}</td>
                        <td style={tdStyle}>
                          <span
                            style={
                              entrega.estado === "done"
                                ? chip("var(--color-sky-wash)", "var(--color-cyan-edge)")
                                : entrega.estado === "failed"
                                  ? chip("var(--color-error-bg)", "var(--color-error-text)")
                                  : chip("var(--color-warning-bg)", "var(--color-warning-text)")
                            }
                          >
                            {ENTREGA_LABEL[entrega.estado]}
                          </span>
                        </td>
                        <td style={tdStyle}>{entrega.intentos}</td>
                        <td style={tdStyle}>{entrega.respuesta_status || "—"}</td>
                        <td style={tdStyle}>{fecha(entrega.creado_en)}</td>
                        <td style={{ ...tdStyle, maxWidth: 240, fontSize: "12px", color: "var(--color-warm-gray)" }}>
                          {entrega.ultimo_error || "—"}
                        </td>
                      </tr>
                    ))}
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
