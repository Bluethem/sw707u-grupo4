"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { Button, Card, Input } from "@/components/ui";
import { ApiError, apiFetch } from "@/lib/api";
import { ROL_LABEL, type RolUsuario, type UsuarioItem } from "@/lib/usuarios";
import { ModalShell } from "./ModalShell";
import { UsuarioFormModal, mensajeError, type UsuarioModalMode } from "./UsuarioFormModal";
import { selectFieldStyle, tdStyle, thStyle } from "./table-styles";

type MeResponse = { usuario: { id: string; rol: RolUsuario } };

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

const CHIP_ROL: Record<RolUsuario, React.CSSProperties> = {
  administrador: chip("var(--color-sky-wash)", "var(--color-cyan-edge)"),
  cajero: chip("var(--color-stone-border)", "var(--color-soot)"),
  desarrollador: chip("var(--color-warning-bg)", "var(--color-warning-text)"),
  superadmin: chip("var(--color-ink-black)", "var(--color-pure-white)"),
};

function fecha(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "—" : d.toLocaleDateString("es-PE", { day: "2-digit", month: "short", year: "numeric" });
}

export function UsuariosAdmin() {
  const router = useRouter();
  const [items, setItems] = useState<UsuarioItem[]>([]);
  const [yoId, setYoId] = useState<string | null>(null);
  const [miRol, setMiRol] = useState<RolUsuario | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | undefined>();
  const [aviso, setAviso] = useState<{ texto: string; password?: string } | null>(null);
  const [q, setQ] = useState("");
  const [filtroRol, setFiltroRol] = useState<"" | RolUsuario>("");
  const [verInactivos, setVerInactivos] = useState(true);

  const [modal, setModal] = useState<{ mode: UsuarioModalMode; usuario: UsuarioItem | null } | null>(null);
  const [confirmar, setConfirmar] = useState<UsuarioItem | null>(null);
  const [cambiandoId, setCambiandoId] = useState<string | null>(null);
  const [limite, setLimite] = useState<{ max_cajeros: number | null; cajeros_activos: number } | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(undefined);
    try {
      const [lista, me] = await Promise.all([
        apiFetch<UsuarioItem[]>("/api/v1/usuarios"),
        apiFetch<MeResponse>("/api/v1/auth/me"),
      ]);
      setItems(Array.isArray(lista) ? lista : []);
      setYoId(me.usuario.id);
      setMiRol(me.usuario.rol);
      if (me.usuario.rol === "administrador") {
        apiFetch<{ max_cajeros: number | null; cajeros_activos: number }>("/api/v1/usuarios/limite-cajeros")
          .then(setLimite)
          .catch(() => setLimite(null));
      }
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        router.replace("/login");
        return;
      }
      setError(e instanceof Error ? e.message : "Error al cargar usuarios");
    } finally {
      setLoading(false);
    }
  }, [router]);

  useEffect(() => {
    void load();
  }, [load]);

  const visibles = useMemo(() => {
    const term = q.trim().toLowerCase();
    return items.filter(
      (u) =>
        (miRol === "superadmin" || u.rol !== "superadmin") &&
        (!filtroRol || u.rol === filtroRol) &&
        (verInactivos || u.activo) &&
        (!term || u.nombre.toLowerCase().includes(term) || u.email.includes(term)),
    );
  }, [items, q, filtroRol, verInactivos, miRol]);

  const resumen = useMemo(() => {
    const activos = items.filter((u) => u.activo);
    return {
      admins: activos.filter((u) => u.rol === "administrador").length,
      cajeros: activos.filter((u) => u.rol === "cajero").length,
      desarrolladores: activos.filter((u) => u.rol === "desarrollador").length,
      inactivos: items.length - activos.length,
    };
  }, [items]);

  const rolesPermitidos: RolUsuario[] =
    miRol === "superadmin"
      ? ["administrador", "cajero", "desarrollador", "superadmin"]
      : ["administrador", "cajero", "desarrollador"];

  async function cambiarEstado(u: UsuarioItem) {
    setConfirmar(null);
    setCambiandoId(u.id);
    setError(undefined);
    try {
      await apiFetch("/api/v1/usuarios", { method: "PATCH", body: { id: u.id, activo: !u.activo } });
      setAviso({ texto: `${u.nombre || u.email} quedó ${u.activo ? "desactivado: ya no puede iniciar sesión" : "activo"}.` });
      void load();
    } catch (e) {
      setError(e instanceof ApiError ? mensajeError(e) : "No se pudo actualizar");
    } finally {
      setCambiandoId(null);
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
            Usuarios
          </h1>
          <p style={{ margin: "4px 0 0", fontSize: "var(--text-body)", color: "var(--color-warm-gray)" }}>
            {resumen.admins} administrador{resumen.admins === 1 ? "" : "es"} · {resumen.cajeros} cajero
            {resumen.cajeros === 1 ? "" : "s"}
            {resumen.desarrolladores ? ` · ${resumen.desarrolladores} desarrollador${resumen.desarrolladores === 1 ? "" : "es"}` : ""}
            {resumen.inactivos ? ` · ${resumen.inactivos} inactivo${resumen.inactivos === 1 ? "" : "s"}` : ""}
          </p>
          {limite ? (
            <p
              style={{
                margin: "4px 0 0",
                fontSize: "var(--text-body)",
                color:
                  limite.max_cajeros !== null && limite.cajeros_activos >= limite.max_cajeros
                    ? "var(--color-error-text)"
                    : "var(--color-warm-gray)",
              }}
            >
              {limite.max_cajeros === null
                ? `Cajeros activos: ${limite.cajeros_activos} (tu plan no tiene límite)`
                : limite.cajeros_activos >= limite.max_cajeros
                  ? `Usas ${limite.cajeros_activos} de ${limite.max_cajeros} cajeros: desactiva uno o pide ampliar el límite para agregar otro`
                  : `Cajeros activos: ${limite.cajeros_activos} de ${limite.max_cajeros} que permite tu plan`}
            </p>
          ) : null}
        </div>
        <Button type="button" onClick={() => setModal({ mode: "create", usuario: null })}>
          Nuevo usuario
        </Button>
      </div>

      {aviso ? (
        <Card
          style={{
            padding: "var(--spacing-12) var(--spacing-16)",
            boxShadow: "none",
            marginBottom: "var(--spacing-12)",
            background: "var(--color-sky-wash)",
            display: "flex",
            alignItems: "center",
            gap: "var(--spacing-12)",
            flexWrap: "wrap",
          }}
        >
          <span style={{ fontSize: "var(--text-body)" }}>{aviso.texto}</span>
          {aviso.password ? (
            <>
              <code
                style={{
                  padding: "2px 8px",
                  background: "var(--color-pure-white)",
                  borderRadius: "var(--radius-inputs)",
                  fontSize: "var(--text-body)",
                }}
              >
                {aviso.password}
              </code>
              <Button
                type="button"
                variant="ghost"
                style={{ padding: "2px 10px" }}
                onClick={() => void navigator.clipboard?.writeText(aviso.password ?? "")}
              >
                Copiar
              </Button>
            </>
          ) : null}
          <Button
            type="button"
            variant="ghost"
            style={{ padding: "2px 10px", marginLeft: "auto" }}
            onClick={() => setAviso(null)}
            aria-label="Cerrar aviso"
          >
            ✕
          </Button>
        </Card>
      ) : null}

      <Card style={{ padding: "var(--spacing-16)", boxShadow: "none" }}>
        <div
          style={{
            display: "flex",
            flexWrap: "wrap",
            gap: "var(--spacing-12)",
            alignItems: "flex-end",
            marginBottom: "var(--spacing-12)",
          }}
        >
          <div style={{ minWidth: 240, flex: "1 1 240px" }}>
            <Input label="Buscar" placeholder="Nombre o correo" value={q} onChange={(e) => setQ(e.target.value)} />
          </div>
          <label style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)" }}>
            <span style={{ fontSize: "var(--text-body)", color: "var(--color-warm-gray)", fontWeight: "var(--font-weight-medium)" }}>
              Rol
            </span>
            <select
              value={filtroRol}
              onChange={(e) => setFiltroRol(e.target.value as "" | RolUsuario)}
              style={selectFieldStyle}
            >
              <option value="">Todos</option>
              <option value="administrador">Administrador</option>
              <option value="cajero">Cajero</option>
              <option value="desarrollador">Desarrollador</option>
            </select>
          </label>
          <label style={{ display: "flex", alignItems: "center", gap: "var(--spacing-8)", paddingBottom: 6 }}>
            <input type="checkbox" checked={verInactivos} onChange={(e) => setVerInactivos(e.target.checked)} />
            <span style={{ fontSize: "var(--text-body)" }}>Mostrar inactivos</span>
          </label>
        </div>

        {error ? (
          <p role="alert" style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)", fontSize: "var(--text-body)" }}>
            {error}
          </p>
        ) : null}

        {loading ? (
          <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>Cargando…</p>
        ) : visibles.length === 0 ? (
          <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>
            {items.length === 0 ? "No hay usuarios." : "Ningún usuario coincide con los filtros."}
          </p>
        ) : (
          <div style={{ overflowX: "auto" }}>
            <table style={{ width: "100%", borderCollapse: "collapse" }}>
              <thead>
                <tr>
                  <th style={thStyle}>Nombre</th>
                  <th style={thStyle}>Correo</th>
                  <th style={thStyle}>Rol</th>
                  <th style={thStyle}>Estado</th>
                  <th style={thStyle}>Creado</th>
                  <th style={thStyle}>Acciones</th>
                </tr>
              </thead>
              <tbody>
                {visibles.map((u) => {
                  const yo = u.id === yoId;
                  return (
                    <tr key={u.id} style={{ opacity: u.activo ? 1 : 0.6 }}>
                      <td style={tdStyle}>
                        {u.nombre || "—"}
                        {yo ? <span style={{ color: "var(--color-warm-gray)" }}> (tú)</span> : null}
                      </td>
                      <td style={tdStyle}>{u.email}</td>
                      <td style={tdStyle}>
                        <span style={CHIP_ROL[u.rol]}>{ROL_LABEL[u.rol] ?? u.rol}</span>
                      </td>
                      <td style={tdStyle}>
                        <span
                          style={
                            u.activo
                              ? chip("var(--color-pure-white)", "var(--color-ink-black)")
                              : chip("var(--color-error-bg)", "var(--color-error-text)")
                          }
                        >
                          {u.activo ? "Activo" : "Inactivo"}
                        </span>
                      </td>
                      <td style={tdStyle}>{fecha(u.creado_en)}</td>
                      <td style={{ ...tdStyle, whiteSpace: "nowrap" }}>
                        <div style={{ display: "flex", flexWrap: "wrap", gap: "var(--spacing-4)" }}>
                          <Button
                            type="button"
                            variant="ghost"
                            style={{ padding: "4px 10px" }}
                            onClick={() => setModal({ mode: "edit", usuario: u })}
                          >
                            Editar
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            style={{ padding: "4px 10px" }}
                            onClick={() => setModal({ mode: "password", usuario: u })}
                          >
                            Restablecer contraseña
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            style={{ padding: "4px 10px" }}
                            disabled={yo || cambiandoId === u.id}
                            title={yo ? "No puedes desactivar tu propia cuenta" : undefined}
                            onClick={() => (u.activo ? setConfirmar(u) : void cambiarEstado(u))}
                          >
                            {u.activo ? "Desactivar" : "Activar"}
                          </Button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <UsuarioFormModal
        open={modal !== null}
        mode={modal?.mode ?? "create"}
        usuario={modal?.usuario ?? null}
        esUnoMismo={modal?.usuario?.id === yoId}
        rolesPermitidos={rolesPermitidos}
        onClose={() => setModal(null)}
        onSaved={({ usuario, passwordTemporal }) => {
          const quien = usuario.nombre || usuario.email;
          if (modal?.mode === "create") {
            setAviso({ texto: `Usuario ${quien} creado. Contraseña temporal:`, password: passwordTemporal });
          } else if (modal?.mode === "password") {
            setAviso({ texto: `Se cerraron las sesiones abiertas de ${quien}. Nueva contraseña temporal:`, password: passwordTemporal });
          } else {
            setAviso({ texto: `Cambios de ${quien} guardados.` });
          }
          void load();
        }}
      />

      <ModalShell open={confirmar !== null} title="Desactivar usuario" onClose={() => setConfirmar(null)}>
        <p style={{ margin: "0 0 var(--spacing-12)", fontSize: "var(--text-body)" }}>
          {confirmar?.nombre || confirmar?.email} no podrá iniciar sesión y su sesión abierta se cerrará. Sus
          comprobantes emitidos se conservan. Puedes reactivarlo cuando quieras.
        </p>
        <div style={{ display: "flex", justifyContent: "flex-end", gap: "var(--spacing-8)" }}>
          <Button type="button" variant="ghost" onClick={() => setConfirmar(null)}>
            Cancelar
          </Button>
          <Button type="button" onClick={() => confirmar && void cambiarEstado(confirmar)}>
            Desactivar
          </Button>
        </div>
      </ModalShell>
    </>
  );
}
