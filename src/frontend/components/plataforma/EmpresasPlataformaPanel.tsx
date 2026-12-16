"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Button, Card, Input } from "@/components/ui";
import { tdStyle, thStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";
import type { EmpresaResumen } from "@/lib/plataforma";

function fecha(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? "—"
    : d.toLocaleDateString("es-PE", { day: "2-digit", month: "short", year: "numeric" });
}

export function EmpresasPlataformaPanel() {
  const router = useRouter();
  const [items, setItems] = useState<EmpresaResumen[]>([]);
  const [q, setQ] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | undefined>();
  const [cambiando, setCambiando] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(undefined);
    try {
      const lista = await apiFetch<EmpresaResumen[]>("/api/v1/plataforma/empresas");
      setItems(Array.isArray(lista) ? lista : []);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        router.replace("/login");
        return;
      }
      setError(e instanceof Error ? e.message : "No se pudieron cargar las empresas");
    } finally {
      setLoading(false);
    }
  }, [router]);

  useEffect(() => {
    void load();
  }, [load]);

  async function cambiarActiva(empresa: EmpresaResumen) {
    if (empresa.activa && !window.confirm(`¿Desactivar ${empresa.razon_social}? Sus usuarios no podrán iniciar sesión.`)) {
      return;
    }
    setCambiando(empresa.id);
    setError(undefined);
    try {
      await apiFetch(`/api/v1/plataforma/empresas/${empresa.id}`, {
        method: "PATCH",
        body: { activa: !empresa.activa },
      });
      void load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo actualizar la empresa");
    } finally {
      setCambiando(null);
    }
  }

  async function fijarLimite(empresa: EmpresaResumen, valor: string) {
    const max = valor.trim() === "" ? 0 : Number(valor);
    if (!Number.isInteger(max) || max < 0) {
      setError("El límite de cajeros es un número entero (0 = sin límite)");
      return;
    }
    if (max === (empresa.max_cajeros ?? 0)) return;
    setCambiando(empresa.id);
    setError(undefined);
    try {
      await apiFetch(`/api/v1/plataforma/empresas/${empresa.id}`, { method: "PATCH", body: { max_cajeros: max } });
      void load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo cambiar el límite de cajeros");
      void load();
    } finally {
      setCambiando(null);
    }
  }

  const visibles = items.filter((e) => {
    const term = q.trim().toLowerCase();
    return !term || e.razon_social.toLowerCase().includes(term) || e.ruc.includes(term);
  });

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
          Empresas
        </h1>
        <p style={{ margin: "4px 0 0", color: "var(--color-warm-gray)" }}>
          Tenants registrados. Solo metadatos y estado; sin acceso a productos ni comprobantes. El límite de
          cajeros fija cuántos cajeros activos puede tener cada empresa (vacío o 0 = sin límite); los usuarios
          los administra la propia empresa.
        </p>
      </div>

      {error ? (
        <p role="alert" style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)" }}>
          {error}
        </p>
      ) : null}

      <Card style={{ padding: "var(--spacing-16)", boxShadow: "none" }}>
        <div style={{ marginBottom: "var(--spacing-12)", maxWidth: 360 }}>
          <Input label="Buscar" placeholder="RUC o razón social" value={q} onChange={(e) => setQ(e.target.value)} />
        </div>
        {loading ? (
          <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>Cargando…</p>
        ) : visibles.length === 0 ? (
          <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>No hay empresas.</p>
        ) : (
          <div style={{ overflowX: "auto" }}>
            <table style={{ width: "100%", borderCollapse: "collapse" }}>
              <thead>
                <tr>
                  <th style={thStyle}>RUC</th>
                  <th style={thStyle}>Razón social</th>
                  <th style={thStyle}>Usuarios</th>
                  <th style={thStyle}>Cajeros activos / límite</th>
                  <th style={thStyle}>Comprobantes</th>
                  <th style={thStyle}>Creada</th>
                  <th style={thStyle}>Estado</th>
                  <th style={thStyle}>Acción</th>
                </tr>
              </thead>
              <tbody>
                {visibles.map((empresa) => (
                  <tr key={empresa.id}>
                    <td style={tdStyle}>
                      <code>{empresa.ruc}</code>
                    </td>
                    <td style={tdStyle}>{empresa.razon_social}</td>
                    <td style={tdStyle}>{empresa.usuarios}</td>
                    <td style={tdStyle}>
                      <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                        <span
                          style={{
                            color:
                              empresa.max_cajeros !== null && empresa.cajeros_activos >= empresa.max_cajeros
                                ? "var(--color-error-text)"
                                : undefined,
                          }}
                        >
                          {empresa.cajeros_activos} /
                        </span>
                        <input
                          key={`${empresa.id}-${empresa.max_cajeros ?? 0}`}
                          type="number"
                          min={0}
                          aria-label={`Límite de cajeros de ${empresa.razon_social}`}
                          defaultValue={empresa.max_cajeros ?? ""}
                          placeholder="sin límite"
                          disabled={cambiando === empresa.id}
                          style={{
                            width: 90,
                            padding: "4px 6px",
                            border: "1px solid var(--color-stone-border)",
                            borderRadius: 6,
                            font: "inherit",
                          }}
                          onBlur={(e) => void fijarLimite(empresa, e.target.value)}
                          onKeyDown={(e) => {
                            if (e.key === "Enter") (e.target as HTMLInputElement).blur();
                          }}
                        />
                      </div>
                    </td>
                    <td style={tdStyle}>{empresa.comprobantes}</td>
                    <td style={tdStyle}>{fecha(empresa.creado_en)}</td>
                    <td style={tdStyle}>
                      <span
                        style={{
                          display: "inline-block",
                          padding: "2px 10px",
                          borderRadius: "var(--radius-buttons)",
                          fontSize: "12px",
                          background: empresa.activa ? "var(--color-sky-wash)" : "var(--color-error-bg)",
                          color: empresa.activa ? "var(--color-cyan-edge)" : "var(--color-error-text)",
                        }}
                      >
                        {empresa.activa ? "Activa" : "Inactiva"}
                      </span>
                    </td>
                    <td style={tdStyle}>
                      <Button
                        type="button"
                        variant="ghost"
                        style={{ padding: "4px 10px" }}
                        disabled={cambiando === empresa.id}
                        onClick={() => void cambiarActiva(empresa)}
                      >
                        {empresa.activa ? "Desactivar" : "Activar"}
                      </Button>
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
