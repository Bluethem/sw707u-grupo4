"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Button, Card } from "@/components/ui";
import { ModalShell } from "@/components/admin/ModalShell";
import { selectFieldStyle, tdStyle, thStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";
import {
  ESTADO_LABEL,
  type CredencialesTenant,
  type EstadoSolicitud,
  type Solicitud,
  type VerificacionRUC,
} from "@/lib/solicitudes";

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

const CHIP_ESTADO: Record<EstadoSolicitud, React.CSSProperties> = {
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

export function SolicitudesPanel() {
  const router = useRouter();
  const [items, setItems] = useState<Solicitud[]>([]);
  const [filtro, setFiltro] = useState<"" | EstadoSolicitud>("pendiente");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | undefined>();
  const [aprobar, setAprobar] = useState<Solicitud | null>(null);
  const [rechazar, setRechazar] = useState<Solicitud | null>(null);
  const [motivo, setMotivo] = useState("");
  const [credenciales, setCredenciales] = useState<CredencialesTenant | null>(null);
  const [guardando, setGuardando] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError(undefined);
    try {
      const query = filtro ? `?estado=${filtro}` : "";
      const lista = await apiFetch<Solicitud[]>(`/api/v1/plataforma/solicitudes${query}`);
      setItems(Array.isArray(lista) ? lista : []);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        router.replace("/login");
        return;
      }
      if (e instanceof ApiError && e.status === 403) {
        router.replace("/admin");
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
      const data = await apiFetch<CredencialesTenant>(
        `/api/v1/plataforma/solicitudes/${aprobar.id}/aprobar`,
        { method: "POST" },
      );
      setAprobar(null);
      setCredenciales(data);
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
      await apiFetch(`/api/v1/plataforma/solicitudes/${rechazar.id}/rechazar`, {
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

  function copiar(texto: string) {
    void navigator.clipboard?.writeText(texto);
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
            Solicitudes de acceso
          </h1>
          <p style={{ margin: "4px 0 0", color: "var(--color-warm-gray)" }}>
            Empresas externas que piden usar la API. Al aprobar se crea su empresa, admin y series. La API key la
            crea después el desarrollador del tenant.
          </p>
        </div>
        <label style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)" }}>
          <span style={{ fontSize: "12px", color: "var(--color-warm-gray)", fontWeight: "var(--font-weight-medium)" }}>
            Estado
          </span>
          <select
            value={filtro}
            onChange={(e) => setFiltro(e.target.value as "" | EstadoSolicitud)}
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
                  <th style={thStyle}>Empresa</th>
                  <th style={thStyle}>RUC</th>
                  <th style={thStyle}>Responsable</th>
                  <th style={thStyle}>Solicitud</th>
                  <th style={thStyle}>Estado</th>
                  <th style={thStyle}>Acciones</th>
                </tr>
              </thead>
              <tbody>
                {items.map((solicitud) => (
                  <tr key={solicitud.id}>
                    <td style={tdStyle}>{solicitud.razon_social}</td>
                    <td style={tdStyle}>
                      <code>{solicitud.ruc}</code>
                      <VerificacionSunat v={solicitud.ruc_verificacion} razon={solicitud.razon_social} />
                    </td>
                    <td style={tdStyle}>
                      <div>{solicitud.admin_nombre}</div>
                      <div style={{ fontSize: "12px", color: "var(--color-warm-gray)" }}>{solicitud.admin_email}</div>
                      <div style={{ fontSize: "12px", marginTop: 2 }}>
                        {solicitud.email_verificado_en ? (
                          <span style={{ color: "var(--color-success-text, #1a7f37)" }}>✓ Correo confirmado</span>
                        ) : (
                          <span style={{ color: "var(--color-error-text)" }}>Correo sin confirmar</span>
                        )}
                      </div>
                    </td>
                    <td style={tdStyle}>{fecha(solicitud.creado_en)}</td>
                    <td style={tdStyle}>
                      <span style={CHIP_ESTADO[solicitud.estado]}>{ESTADO_LABEL[solicitud.estado]}</span>
                      {solicitud.estado === "rechazada" && solicitud.motivo_rechazo ? (
                        <div style={{ fontSize: "12px", color: "var(--color-warm-gray)", marginTop: 4 }}>
                          {solicitud.motivo_rechazo}
                        </div>
                      ) : null}
                    </td>
                    <td style={tdStyle}>
                      {solicitud.estado === "pendiente" ? (
                        <div style={{ display: "flex", gap: "var(--spacing-4)", flexWrap: "wrap" }}>
                          <Button
                            type="button"
                            style={{ padding: "4px 10px" }}
                            onClick={() => setAprobar(solicitud)}
                            disabled={!solicitud.email_verificado_en}
                            title={solicitud.email_verificado_en ? undefined : "El solicitante aún no confirma su correo"}
                          >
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
                        <span style={{ color: "var(--color-warm-gray)", fontSize: "12px" }}>
                          {solicitud.revisado_en ? `Revisada ${fecha(solicitud.revisado_en)}` : "—"}
                        </span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <ModalShell open={aprobar !== null} title="Aprobar solicitud" onClose={() => setAprobar(null)}>
        <p style={{ margin: "0 0 var(--spacing-12)" }}>
          Se creará la empresa <strong>{aprobar?.razon_social}</strong> (RUC {aprobar?.ruc}) con su administrador y
          las series B001/F001. La API key no se crea aquí: la genera el usuario desarrollador del tenant.
        </p>
        {aprobar?.ruc_verificacion?.fuente !== "padron_sunat" ? (
          <p role="alert" style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)", fontSize: "13px" }}>
            El RUC no se contrastó con el padrón de SUNAT (no hay padrón importado). Verifícalo manualmente antes de
            aprobar.
          </p>
        ) : aprobar && !aprobar.ruc_verificacion.coincide_razon_social ? (
          <p role="alert" style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)", fontSize: "13px" }}>
            La razón social declarada no coincide con la de SUNAT ({aprobar.ruc_verificacion.razon_social}).
          </p>
        ) : null}
        <div style={{ display: "flex", justifyContent: "flex-end", gap: "var(--spacing-8)" }}>
          <Button type="button" variant="ghost" onClick={() => setAprobar(null)} disabled={guardando}>
            Cancelar
          </Button>
          <Button type="button" onClick={() => void confirmarAprobar()} disabled={guardando}>
            {guardando ? "Aprobando…" : "Aprobar y crear tenant"}
          </Button>
        </div>
      </ModalShell>

      <ModalShell open={rechazar !== null} title="Rechazar solicitud" onClose={() => setRechazar(null)}>
        <p style={{ margin: "0 0 var(--spacing-8)" }}>
          Indica el motivo. Quedará registrado en la solicitud de {rechazar?.razon_social}.
        </p>
        <textarea
          value={motivo}
          onChange={(e) => setMotivo(e.target.value)}
          rows={3}
          placeholder="Ej. RUC no verificable, datos incompletos…"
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
        open={credenciales !== null}
        title="Tenant creado: guarda estas credenciales"
        onClose={() => setCredenciales(null)}
        maxWidth={620}
      >
        <p style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)" }}>
          La contraseña no se volverá a mostrar. Guárdala antes de cerrar.
        </p>
        {credenciales ? (
          <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-12)" }}>
            {[
              ["Empresa", `${credenciales.razon_social} (RUC ${credenciales.ruc})`],
              ["Admin", credenciales.admin_email],
              ["Contraseña temporal", credenciales.admin_password],
            ].map(([label, valor]) => (
              <div key={label} style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)" }}>
                <span style={{ fontSize: "12px", color: "var(--color-warm-gray)" }}>{label}</span>
                <div style={{ display: "flex", gap: "var(--spacing-8)", alignItems: "center", flexWrap: "wrap" }}>
                  <code
                    style={{
                      padding: "6px 10px",
                      background: "var(--color-stone-canvas)",
                      borderRadius: "var(--radius-inputs)",
                      wordBreak: "break-all",
                    }}
                  >
                    {valor}
                  </code>
                  <Button type="button" variant="ghost" style={{ padding: "4px 10px" }} onClick={() => copiar(valor)}>
                    Copiar
                  </Button>
                </div>
              </div>
            ))}
            <div style={{ display: "flex", justifyContent: "flex-end" }}>
              <Button type="button" onClick={() => setCredenciales(null)}>
                Ya las guardé
              </Button>
            </div>
          </div>
        ) : null}
      </ModalShell>
    </>
  );
}

function VerificacionSunat({ v, razon }: { v?: VerificacionRUC | null; razon: string }) {
  const pie: React.CSSProperties = { fontSize: "12px", marginTop: 2, color: "var(--color-warm-gray)" };
  if (!v || v.fuente !== "padron_sunat") {
    return <div style={pie}>Sin verificar en SUNAT</div>;
  }
  return (
    <div style={pie} title={v.direccion || undefined}>
      <div>
        SUNAT: {v.estado} · {v.condicion}
      </div>
      {v.razon_social && v.razon_social.toUpperCase() !== razon.toUpperCase() ? (
        <div style={{ color: v.coincide_razon_social ? undefined : "var(--color-error-text)" }}>{v.razon_social}</div>
      ) : null}
    </div>
  );
}
