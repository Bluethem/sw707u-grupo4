"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Button, Card, Input } from "@/components/ui";
import { tdStyle, thStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";

type Item = {
  catalogo: "03" | "07" | "09";
  codigo: string;
  descripcion: string;
  valor?: string;
  soportado: boolean;
  habilitado: boolean;
  oficial: boolean;
  orden: number;
  uso: number;
};

const CATALOGOS = [
  {
    id: "03" as const,
    nombre: "Catálogo 03 · Unidades de medida",
    ayuda:
      "Códigos UN/ECE rec 20 que exige SUNAT en el XML. Solo lo habilitado aquí lo pueden elegir las empresas en su configuración.",
  },
  {
    id: "07" as const,
    nombre: "Catálogo 07 · Afectación del IGV",
    ayuda:
      "Tipos de afectación del IGV. Solo se pueden habilitar los que el sistema ya sabe calcular y enviar a SUNAT (marcados como soportados).",
  },
  {
    id: "09" as const,
    nombre: "Catálogo 09 · Motivos de nota de crédito",
    ayuda:
      "Motivos que las empresas pueden elegir al emitir una nota de crédito. Hoy el sistema soporta anulación de la operación (01), devolución total (06) y devolución por ítem (07).",
  },
];

const pill = (fondo: string, color: string): React.CSSProperties => ({
  display: "inline-block",
  padding: "2px 10px",
  borderRadius: "var(--radius-buttons)",
  fontSize: "12px",
  background: fondo,
  color,
});

export function CatalogosSunatPanel() {
  const router = useRouter();
  const [catalogo, setCatalogo] = useState<"03" | "07" | "09">("03");
  const [items, setItems] = useState<Item[]>([]);
  const [q, setQ] = useState("");
  const [soloHabilitados, setSoloHabilitados] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | undefined>();
  const [aviso, setAviso] = useState<string | undefined>();
  const [ocupado, setOcupado] = useState<string | null>(null);
  const [nuevoCodigo, setNuevoCodigo] = useState("");
  const [nuevaDesc, setNuevaDesc] = useState("");
  const [editando, setEditando] = useState<{ codigo: string; descripcion: string } | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(undefined);
    try {
      const lista = await apiFetch<Item[]>(`/api/v1/plataforma/catalogos-sunat?catalogo=${catalogo}`);
      setItems(Array.isArray(lista) ? lista : []);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        router.replace("/login");
        return;
      }
      setError(e instanceof Error ? e.message : "No se pudo cargar el catálogo");
    } finally {
      setLoading(false);
    }
  }, [catalogo, router]);

  useEffect(() => {
    void load();
  }, [load]);

  async function ejecutar(clave: string, accion: () => Promise<unknown>, ok: string) {
    setOcupado(clave);
    setError(undefined);
    setAviso(undefined);
    try {
      await accion();
      setAviso(ok);
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo completar la acción");
    } finally {
      setOcupado(null);
    }
  }

  const cambiar = (item: Item, body: Record<string, unknown>, ok: string) =>
    ejecutar(
      item.codigo,
      () => apiFetch(`/api/v1/plataforma/catalogos-sunat/${item.catalogo}/${encodeURIComponent(item.codigo)}`, { method: "PATCH", body }),
      ok,
    );

  function eliminar(item: Item) {
    if (!window.confirm(`¿Eliminar ${item.codigo} (${item.descripcion}) del catálogo? Se quitará de la configuración de las empresas.`)) {
      return;
    }
    void ejecutar(
      item.codigo,
      () => apiFetch(`/api/v1/plataforma/catalogos-sunat/${item.catalogo}/${encodeURIComponent(item.codigo)}`, { method: "DELETE" }),
      `${item.codigo} eliminado`,
    );
  }

  function crear(e: React.FormEvent) {
    e.preventDefault();
    void ejecutar(
      "nuevo",
      async () => {
        await apiFetch("/api/v1/plataforma/catalogos-sunat", {
          method: "POST",
          body: { catalogo, codigo: nuevoCodigo, descripcion: nuevaDesc },
        });
        setNuevoCodigo("");
        setNuevaDesc("");
      },
      "Código agregado (queda deshabilitado hasta que lo habilites)",
    );
  }

  const info = CATALOGOS.find((c) => c.id === catalogo)!;
  const term = q.trim().toLowerCase();
  const visibles = items.filter(
    (i) =>
      (!soloHabilitados || i.habilitado) &&
      (!term || i.codigo.toLowerCase().includes(term) || i.descripcion.toLowerCase().includes(term)),
  );
  const habilitados = items.filter((i) => i.habilitado).length;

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
          Catálogos SUNAT
        </h1>
        <p style={{ margin: "4px 0 0", color: "var(--color-warm-gray)" }}>
          Códigos oficiales de los anexos de facturación electrónica. Lo que habilites aquí es lo que cada empresa
          puede activar en su configuración; lo que deshabilites deja de poder usarse en productos nuevos.
        </p>
      </div>

      <div style={{ display: "flex", gap: 8, marginBottom: "var(--spacing-12)", flexWrap: "wrap" }}>
        {CATALOGOS.map((c) => (
          <Button
            key={c.id}
            type="button"
            variant={c.id === catalogo ? undefined : "ghost"}
            onClick={() => {
              setCatalogo(c.id);
              setEditando(null);
              setAviso(undefined);
            }}
          >
            {c.nombre}
          </Button>
        ))}
      </div>

      {error ? (
        <p role="alert" style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)" }}>
          {error}
        </p>
      ) : null}
      {aviso ? <p style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-cyan-edge)" }}>{aviso}</p> : null}

      <Card style={{ padding: "var(--spacing-16)", boxShadow: "none", marginBottom: "var(--spacing-16)" }}>
        <p style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-warm-gray)", fontSize: 13 }}>
          {info.ayuda} Habilitados: <strong>{habilitados}</strong> de {items.length}.
        </p>
        <div style={{ display: "flex", gap: 12, alignItems: "flex-end", flexWrap: "wrap", marginBottom: "var(--spacing-12)" }}>
          <div style={{ minWidth: 260 }}>
            <Input label="Buscar" placeholder="Código o descripción" value={q} onChange={(e) => setQ(e.target.value)} />
          </div>
          <label style={{ display: "flex", gap: 6, alignItems: "center", fontSize: 13 }}>
            <input type="checkbox" checked={soloHabilitados} onChange={(e) => setSoloHabilitados(e.target.checked)} />
            Solo habilitados
          </label>
        </div>
        {loading ? (
          <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>Cargando…</p>
        ) : visibles.length === 0 ? (
          <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>No hay códigos.</p>
        ) : (
          <div style={{ overflowX: "auto" }}>
            <table style={{ width: "100%", borderCollapse: "collapse" }}>
              <thead>
                <tr>
                  <th style={thStyle}>Código</th>
                  <th style={thStyle}>Descripción</th>
                  {catalogo !== "03" ? <th style={thStyle}>Soporte</th> : null}
                  <th style={thStyle}>Productos</th>
                  <th style={thStyle}>Estado</th>
                  <th style={thStyle}>Acciones</th>
                </tr>
              </thead>
              <tbody>
                {visibles.map((item) => (
                  <tr key={item.codigo}>
                    <td style={tdStyle}>
                      <code>{item.codigo}</code>
                      {!item.oficial ? (
                        <span style={{ ...pill("var(--color-sky-wash)", "var(--color-warm-gray)"), marginLeft: 6 }}>propio</span>
                      ) : null}
                    </td>
                    <td style={tdStyle}>
                      {editando?.codigo === item.codigo ? (
                        <form
                          style={{ display: "flex", gap: 6 }}
                          onSubmit={(e) => {
                            e.preventDefault();
                            void cambiar(item, { descripcion: editando.descripcion }, "Descripción actualizada").then(() =>
                              setEditando(null),
                            );
                          }}
                        >
                          <input
                            autoFocus
                            value={editando.descripcion}
                            onChange={(e) => setEditando({ codigo: item.codigo, descripcion: e.target.value })}
                            style={{ flex: 1, padding: "4px 6px", font: "inherit", border: "1px solid var(--color-stone-border)", borderRadius: 6 }}
                          />
                          <Button type="submit" style={{ padding: "4px 10px" }}>
                            Guardar
                          </Button>
                          <Button type="button" variant="ghost" style={{ padding: "4px 10px" }} onClick={() => setEditando(null)}>
                            Cancelar
                          </Button>
                        </form>
                      ) : (
                        item.descripcion
                      )}
                    </td>
                    {catalogo !== "03" ? (
                      <td style={tdStyle}>
                        {item.soportado ? (
                          <span style={pill("var(--color-sky-wash)", "var(--color-cyan-edge)")}>Soportado</span>
                        ) : (
                          <span style={pill("var(--color-stone-border)", "var(--color-warm-gray)")}>Pendiente de implementar</span>
                        )}
                      </td>
                    ) : null}
                    <td style={tdStyle}>{item.uso}</td>
                    <td style={tdStyle}>
                      {item.habilitado ? (
                        <span style={pill("var(--color-sky-wash)", "var(--color-cyan-edge)")}>Habilitado</span>
                      ) : (
                        <span style={pill("var(--color-error-bg)", "var(--color-error-text)")}>Deshabilitado</span>
                      )}
                    </td>
                    <td style={tdStyle}>
                      <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
                        <Button
                          type="button"
                          variant="ghost"
                          style={{ padding: "4px 10px" }}
                          disabled={ocupado === item.codigo || (!item.habilitado && !item.soportado)}
                          title={!item.soportado ? "El sistema todavía no calcula este tipo" : undefined}
                          onClick={() =>
                            void cambiar(item, { habilitado: !item.habilitado }, `${item.codigo} ${item.habilitado ? "deshabilitado" : "habilitado"}`)
                          }
                        >
                          {item.habilitado ? "Deshabilitar" : "Habilitar"}
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          style={{ padding: "4px 10px" }}
                          disabled={ocupado === item.codigo}
                          onClick={() => setEditando({ codigo: item.codigo, descripcion: item.descripcion })}
                        >
                          Editar
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          style={{ padding: "4px 10px" }}
                          disabled={ocupado === item.codigo || item.uso > 0}
                          title={item.uso > 0 ? "Lo usan productos: deshabilítalo en lugar de eliminarlo" : undefined}
                          onClick={() => eliminar(item)}
                        >
                          Eliminar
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

      <Card style={{ padding: "var(--spacing-16)", boxShadow: "none" }}>
        <h2 style={{ margin: "0 0 var(--spacing-8)", fontSize: 16 }}>Agregar código</h2>
        <p style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-warm-gray)", fontSize: 13 }}>
          {catalogo === "03"
            ? "Usa el código UN/ECE rec 20 exacto (1 a 3 letras o números), por ejemplo GRM para gramo. Se crea deshabilitado."
            : "Un código nuevo queda como pendiente de implementar: no podrá habilitarse hasta que el sistema sepa procesarlo."}
        </p>
        <form onSubmit={crear} style={{ display: "flex", gap: 12, alignItems: "flex-end", flexWrap: "wrap" }}>
          <div style={{ width: 140 }}>
            <Input label="Código" value={nuevoCodigo} onChange={(e) => setNuevoCodigo(e.target.value.toUpperCase())} />
          </div>
          <div style={{ minWidth: 280, flex: 1 }}>
            <Input label="Descripción" value={nuevaDesc} onChange={(e) => setNuevaDesc(e.target.value)} />
          </div>
          <Button type="submit" disabled={ocupado === "nuevo" || !nuevoCodigo.trim() || !nuevaDesc.trim()}>
            Agregar
          </Button>
        </form>
      </Card>
    </>
  );
}
