"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Button, Card, Input } from "@/components/ui";
import { ModalShell } from "@/components/admin/ModalShell";
import { selectFieldStyle, tdStyle, thStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";
import type { EmpresaResumen, ResetPasswordResponse, UsuarioResumen } from "@/lib/plataforma";

function fecha(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? "—"
    : d.toLocaleDateString("es-PE", { day: "2-digit", month: "short", year: "numeric" });
}

export function UsuariosPlataformaPanel() {
  const router = useRouter();
  const [empresas, setEmpresas] = useState<EmpresaResumen[]>([]);
  const [items, setItems] = useState<UsuarioResumen[]>([]);
  const [empresaID, setEmpresaID] = useState("");
  const [q, setQ] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | undefined>();
  const [cambiando, setCambiando] = useState<string | null>(null);
  const [reset, setReset] = useState<ResetPasswordResponse | null>(null);
  const [reseteando, setReseteando] = useState<UsuarioResumen | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(undefined);
    try {
      const params = new URLSearchParams();
      if (empresaID) params.set("empresa_id", empresaID);
      if (q.trim()) params.set("q", q.trim());
      const [usuarios, listaEmpresas] = await Promise.all([
        apiFetch<UsuarioResumen[]>(`/api/v1/plataforma/usuarios?${params.toString()}`),
        apiFetch<EmpresaResumen[]>("/api/v1/plataforma/empresas"),
      ]);
      setItems(Array.isArray(usuarios) ? usuarios : []);
      setEmpresas(Array.isArray(listaEmpresas) ? listaEmpresas : []);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        router.replace("/login");
        return;
      }
      setError(e instanceof Error ? e.message : "No se pudieron cargar los usuarios");
    } finally {
      setLoading(false);
    }
  }, [empresaID, q, router]);

  useEffect(() => {
    void load();
  }, [load]);

  async function cambiarActivo(usuario: UsuarioResumen) {
    setCambiando(usuario.id);
    setError(undefined);
    try {
      await apiFetch(`/api/v1/plataforma/usuarios/${usuario.id}`, {
        method: "PATCH",
        body: { activo: !usuario.activo },
      });
      void load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo actualizar el usuario");
    } finally {
      setCambiando(null);
    }
  }

  async function confirmarReset() {
    if (!reseteando) return;
    setCambiando(reseteando.id);
    setError(undefined);
    try {
      const data = await apiFetch<ResetPasswordResponse>(
        `/api/v1/plataforma/usuarios/${reseteando.id}/reset-password`,
        { method: "POST" },
      );
      setReseteando(null);
      setReset(data);
      void load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo resetear la contraseña");
    } finally {
      setCambiando(null);
    }
  }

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
          Usuarios
        </h1>
        <p style={{ margin: "4px 0 0", color: "var(--color-warm-gray)" }}>
          Usuarios de todos los tenants. Sin acceso a comprobantes, productos ni API keys.
        </p>
      </div>

      {error ? (
        <p role="alert" style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)" }}>
          {error}
        </p>
      ) : null}

      <Card style={{ padding: "var(--spacing-16)", boxShadow: "none" }}>
        <div style={{ display: "flex", flexWrap: "wrap", gap: "var(--spacing-12)", alignItems: "flex-end", marginBottom: "var(--spacing-12)" }}>
          <div style={{ flex: "1 1 220px" }}>
            <Input label="Buscar" placeholder="Nombre o correo" value={q} onChange={(e) => setQ(e.target.value)} />
          </div>
          <label style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)" }}>
            <span style={{ fontSize: "12px", color: "var(--color-warm-gray)", fontWeight: "var(--font-weight-medium)" }}>
              Empresa
            </span>
            <select value={empresaID} onChange={(e) => setEmpresaID(e.target.value)} style={selectFieldStyle}>
              <option value="">Todas</option>
              {empresas.map((empresa) => (
                <option key={empresa.id} value={empresa.id}>
                  {empresa.razon_social} ({empresa.ruc})
                </option>
              ))}
            </select>
          </label>
        </div>

        {loading ? (
          <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>Cargando…</p>
        ) : items.length === 0 ? (
          <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>No hay usuarios para este filtro.</p>
        ) : (
          <div style={{ overflowX: "auto" }}>
            <table style={{ width: "100%", borderCollapse: "collapse" }}>
              <thead>
                <tr>
                  <th style={thStyle}>Empresa</th>
                  <th style={thStyle}>Usuario</th>
                  <th style={thStyle}>Rol</th>
                  <th style={thStyle}>Estado</th>
                  <th style={thStyle}>Creado</th>
                  <th style={thStyle}>Acciones</th>
                </tr>
              </thead>
              <tbody>
                {items.map((usuario) => (
                  <tr key={usuario.id}>
                    <td style={tdStyle}>
                      <div>{usuario.empresa_nombre}</div>
                      <div style={{ fontSize: "12px", color: "var(--color-warm-gray)" }}>{usuario.empresa_ruc}</div>
                    </td>
                    <td style={tdStyle}>
                      <div>{usuario.nombre || "—"}</div>
                      <div style={{ fontSize: "12px", color: "var(--color-warm-gray)" }}>{usuario.email}</div>
                    </td>
                    <td style={{ ...tdStyle, textTransform: "capitalize" }}>{usuario.rol}</td>
                    <td style={tdStyle}>
                      <span
                        style={{
                          display: "inline-block",
                          padding: "2px 10px",
                          borderRadius: "var(--radius-buttons)",
                          fontSize: "12px",
                          background: usuario.activo ? "var(--color-sky-wash)" : "var(--color-error-bg)",
                          color: usuario.activo ? "var(--color-cyan-edge)" : "var(--color-error-text)",
                        }}
                      >
                        {usuario.activo ? "Activo" : "Inactivo"}
                      </span>
                    </td>
                    <td style={tdStyle}>{fecha(usuario.creado_en)}</td>
                    <td style={tdStyle}>
                      <div style={{ display: "flex", gap: "var(--spacing-4)", flexWrap: "wrap" }}>
                        <Button
                          type="button"
                          variant="ghost"
                          style={{ padding: "4px 10px" }}
                          disabled={cambiando === usuario.id}
                          onClick={() => void cambiarActivo(usuario)}
                        >
                          {usuario.activo ? "Desactivar" : "Activar"}
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          style={{ padding: "4px 10px" }}
                          onClick={() => setReseteando(usuario)}
                        >
                          Reset password
                        </Button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <ModalShell open={reseteando !== null} title="Resetear contraseña" onClose={() => setReseteando(null)}>
        <p style={{ margin: "0 0 var(--spacing-12)" }}>
          Se generará una contraseña temporal para <strong>{reseteando?.email}</strong>, se cerrarán sus sesiones y se
          enviará una invitación si el correo está configurado.
        </p>
        <div style={{ display: "flex", justifyContent: "flex-end", gap: "var(--spacing-8)" }}>
          <Button type="button" variant="ghost" onClick={() => setReseteando(null)} disabled={cambiando !== null}>
            Cancelar
          </Button>
          <Button type="button" onClick={() => void confirmarReset()} disabled={cambiando !== null}>
            {cambiando ? "Reseteando…" : "Resetear"}
          </Button>
        </div>
      </ModalShell>

      <ModalShell open={reset !== null} title="Contraseña temporal" onClose={() => setReset(null)} maxWidth={560}>
        {reset ? (
          <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-12)" }}>
            <p style={{ margin: 0 }}>
              Usuario: <strong>{reset.email}</strong>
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
                {reset.password_temporal}
              </code>
              <Button
                type="button"
                variant="ghost"
                style={{ padding: "4px 10px" }}
                onClick={() => void navigator.clipboard?.writeText(reset.password_temporal)}
              >
                Copiar
              </Button>
            </div>
            <p style={{ margin: 0, fontSize: "13px", color: "var(--color-warm-gray)" }}>
              {reset.invitacion_enviada
                ? "También se encoló una invitación por correo."
                : "El correo está deshabilitado; comparte esta contraseña de forma segura."}
            </p>
            <div style={{ display: "flex", justifyContent: "flex-end" }}>
              <Button type="button" onClick={() => setReset(null)}>
                Cerrar
              </Button>
            </div>
          </div>
        ) : null}
      </ModalShell>
    </>
  );
}
