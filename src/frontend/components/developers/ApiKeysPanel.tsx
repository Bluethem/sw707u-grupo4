"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Button, Card, Input } from "@/components/ui";
import { ModalShell } from "@/components/admin/ModalShell";
import { tdStyle, thStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";
import {
  SCOPES,
  SCOPES_POR_DEFECTO,
  etiquetaScope,
  type APIKeyCreada,
  type APIKeyItem,
  type Scope,
} from "@/lib/api-keys";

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

function fecha(iso?: string | null): string {
  if (!iso) return "—";
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? "—"
    : d.toLocaleString("es-PE", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });
}

type Formulario = {
  nombre: string;
  scopes: Scope[];
  rate: number;
  daily: number;
};

const FORM_INICIAL: Formulario = {
  nombre: "",
  scopes: SCOPES_POR_DEFECTO,
  rate: 60,
  daily: 1000,
};

export function ApiKeysPanel() {
  const router = useRouter();
  const [items, setItems] = useState<APIKeyItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | undefined>();
  const [creada, setCreada] = useState<string | null>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [revocar, setRevocar] = useState<APIKeyItem | null>(null);
  const [guardando, setGuardando] = useState(false);
  const [form, setForm] = useState<Formulario>(FORM_INICIAL);

  const load = useCallback(async () => {
    setLoading(true);
    setError(undefined);
    try {
      const lista = await apiFetch<APIKeyItem[]>("/api/v1/api-keys");
      setItems(Array.isArray(lista) ? lista : []);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        router.replace("/login");
        return;
      }
      setError(e instanceof Error ? e.message : "No se pudieron cargar las API keys");
    } finally {
      setLoading(false);
    }
  }, [router]);

  useEffect(() => {
    void load();
  }, [load]);

  function abrirModal() {
    setForm(FORM_INICIAL);
    setError(undefined);
    setModalOpen(true);
  }

  function toggleScope(scope: Scope, activo: boolean) {
    setForm((actual) => ({
      ...actual,
      scopes: activo ? [...actual.scopes, scope] : actual.scopes.filter((s) => s !== scope),
    }));
  }

  async function crear() {
    setError(undefined);
    if (form.scopes.length === 0) {
      setError("Selecciona al menos un scope.");
      return;
    }
    setGuardando(true);
    try {
      const data = await apiFetch<APIKeyCreada>("/api/v1/api-keys", {
        method: "POST",
        body: {
          nombre: form.nombre.trim(),
          scopes: form.scopes,
          rate_limit_per_min: form.rate,
          daily_request_limit: form.daily,
        },
      });
      setModalOpen(false);
      setCreada(data.key);
      setForm(FORM_INICIAL);
      void load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo crear la API key");
    } finally {
      setGuardando(false);
    }
  }

  async function desactivar(item: APIKeyItem) {
    setRevocar(null);
    setError(undefined);
    try {
      await apiFetch(`/api/v1/api-keys/${item.id}`, { method: "DELETE" });
      void load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo revocar la API key");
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
            API Keys
          </h1>
          <p style={{ margin: "4px 0 0", color: "var(--color-warm-gray)" }}>
            Credenciales de máquina para tu backend. No son un usuario y nunca administran la empresa.
          </p>
        </div>
        <Button type="button" onClick={abrirModal}>
          Nueva API key
        </Button>
      </div>

      {creada ? (
        <Card
          style={{
            padding: "var(--spacing-12) var(--spacing-16)",
            boxShadow: "none",
            marginBottom: "var(--spacing-12)",
            background: "var(--color-sky-wash)",
          }}
        >
          <p style={{ margin: "0 0 var(--spacing-8)", fontWeight: "var(--font-weight-medium)" }}>
            Guarda esta key: no se volverá a mostrar.
          </p>
          <div style={{ display: "flex", flexWrap: "wrap", gap: "var(--spacing-8)", alignItems: "center" }}>
            <code
              style={{
                padding: "6px 10px",
                background: "var(--color-pure-white)",
                borderRadius: "var(--radius-inputs)",
                wordBreak: "break-all",
              }}
            >
              {creada}
            </code>
            <Button type="button" variant="ghost" onClick={() => void navigator.clipboard?.writeText(creada)}>
              Copiar
            </Button>
            <Button type="button" variant="ghost" onClick={() => setCreada(null)} aria-label="Cerrar aviso">
              ✕
            </Button>
          </div>
        </Card>
      ) : null}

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
            Aún no hay API keys. Crea una para conectar tu ecommerce.
          </p>
        ) : (
          <div style={{ overflowX: "auto" }}>
            <table style={{ width: "100%", borderCollapse: "collapse" }}>
              <thead>
                <tr>
                  <th style={thStyle}>Nombre</th>
                  <th style={thStyle}>Key</th>
                  <th style={thStyle}>Scopes</th>
                  <th style={thStyle}>Límites</th>
                  <th style={thStyle}>Creada por</th>
                  <th style={thStyle}>Último uso</th>
                  <th style={thStyle}>Estado</th>
                  <th style={thStyle}>Acciones</th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr key={item.id} style={{ opacity: item.activo ? 1 : 0.6 }}>
                    <td style={tdStyle}>{item.nombre || "—"}</td>
                    <td style={tdStyle}>
                      <code>{item.key_prefix}…</code>
                    </td>
                    <td style={tdStyle}>
                      <div style={{ display: "flex", flexWrap: "wrap", gap: "var(--spacing-4)" }}>
                        {item.scopes.length === 0 ? (
                          <span style={{ color: "var(--color-warm-gray)" }}>—</span>
                        ) : (
                          item.scopes.map((scope) => (
                            <span key={scope} style={chip("var(--color-stone-border)", "var(--color-soot)")}>
                              {etiquetaScope(scope)}
                            </span>
                          ))
                        )}
                      </div>
                    </td>
                    <td style={tdStyle}>
                      {item.rate_limit_per_min}/min · {item.daily_request_limit}/día
                    </td>
                    <td style={tdStyle}>{item.creado_por_email || "—"}</td>
                    <td style={tdStyle}>{fecha(item.ultimo_uso_en)}</td>
                    <td style={tdStyle}>
                      <span
                        style={
                          item.activo
                            ? chip("var(--color-sky-wash)", "var(--color-cyan-edge)")
                            : chip("var(--color-error-bg)", "var(--color-error-text)")
                        }
                      >
                        {item.activo ? "Activa" : "Revocada"}
                      </span>
                    </td>
                    <td style={tdStyle}>
                      <Button
                        type="button"
                        variant="ghost"
                        style={{ padding: "4px 10px" }}
                        disabled={!item.activo}
                        onClick={() => setRevocar(item)}
                      >
                        Revocar
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <ModalShell open={modalOpen} title="Nueva API key" onClose={() => setModalOpen(false)} maxWidth={560}>
        <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-12)" }}>
          <Input
            label="Nombre"
            placeholder="Ecommerce producción"
            value={form.nombre}
            onChange={(e) => setForm({ ...form, nombre: e.target.value })}
            autoComplete="off"
          />

          <div>
            <p style={{ margin: "0 0 var(--spacing-8)", color: "var(--color-warm-gray)", fontWeight: "var(--font-weight-medium)" }}>
              Scopes
            </p>
            <div style={{ display: "grid", gap: "var(--spacing-8)" }}>
              {SCOPES.map((scope) => (
                <label key={scope.value} style={{ display: "flex", gap: "var(--spacing-8)", alignItems: "flex-start" }}>
                  <input
                    type="checkbox"
                    checked={form.scopes.includes(scope.value)}
                    onChange={(e) => toggleScope(scope.value, e.target.checked)}
                    style={{ marginTop: 3 }}
                  />
                  <span>
                    <span style={{ display: "block", fontSize: "var(--text-body)" }}>{scope.label}</span>
                    <span style={{ display: "block", fontSize: "12px", color: "var(--color-warm-gray)" }}>
                      {scope.description}
                    </span>
                  </span>
                </label>
              ))}
            </div>
          </div>

          <div style={{ display: "flex", gap: "var(--spacing-12)", flexWrap: "wrap" }}>
            <div style={{ flex: "1 1 140px" }}>
              <Input
                label="Rate limit por minuto"
                type="number"
                min={1}
                value={form.rate}
                onChange={(e) => setForm({ ...form, rate: Number(e.target.value) })}
              />
            </div>
            <div style={{ flex: "1 1 140px" }}>
              <Input
                label="Cuota diaria"
                type="number"
                min={1}
                value={form.daily}
                onChange={(e) => setForm({ ...form, daily: Number(e.target.value) })}
              />
            </div>
          </div>

          {error ? <p style={{ margin: 0, color: "var(--color-error-text)" }}>{error}</p> : null}

          <div style={{ display: "flex", justifyContent: "flex-end", gap: "var(--spacing-8)" }}>
            <Button type="button" variant="ghost" onClick={() => setModalOpen(false)} disabled={guardando}>
              Cancelar
            </Button>
            <Button type="button" onClick={() => void crear()} disabled={guardando}>
              {guardando ? "Creando…" : "Crear key"}
            </Button>
          </div>
        </div>
      </ModalShell>

      <ModalShell open={revocar !== null} title="Revocar API key" onClose={() => setRevocar(null)}>
        <p style={{ margin: "0 0 var(--spacing-12)" }}>
          {revocar?.nombre || revocar?.key_prefix} dejará de autenticar de inmediato. También se desactivarán sus
          webhooks y se cancelarán las entregas pendientes. Tu integración recibirá 401 hasta que uses otra key.
        </p>
        <div style={{ display: "flex", justifyContent: "flex-end", gap: "var(--spacing-8)" }}>
          <Button type="button" variant="ghost" onClick={() => setRevocar(null)}>
            Cancelar
          </Button>
          <Button type="button" onClick={() => revocar && void desactivar(revocar)}>
            Revocar
          </Button>
        </div>
      </ModalShell>

      <p style={{ marginTop: "var(--spacing-12)", fontSize: "12px", color: "var(--color-warm-gray)" }}>
        La key completa se muestra una sola vez. Si la pierdes, revócala y crea otra.
      </p>
    </>
  );
}
