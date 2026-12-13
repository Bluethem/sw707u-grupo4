"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import { Button, Card, Input } from "@/components/ui";
import { tdStyle, thStyle, selectFieldStyle } from "@/components/admin/table-styles";
import { ApiError, apiFetch } from "@/lib/api";
import type { VerificacionRUC } from "@/lib/solicitudes";
import { PadronCarga } from "./PadronCarga";

type Proveedor = {
  id: string;
  nombre: string;
  sitio?: string;
  docs?: string;
  datos: string;
  sin_token: boolean;
  activo: boolean;
  prioridad: number;
  tiene_token: boolean;
  token_final?: string;
  consultas: number;
  errores: number;
  consultas_hoy: number;
  consultas_mes: number;
  cupo_mensual?: number | null;
  cupo_agotado: boolean;
  limite_diario?: number | null;
  limite_diario_alcanzado: boolean;
  cupo_reportado?: {
    total?: number | null;
    restante: number;
    en: string;
    fuente: "cabeceras" | "manual";
    restante_estimado: number;
  } | null;
  ultimo_uso?: string | null;
  ultimo_error?: string;
  ultimo_error_en?: string | null;
};

type EstadoConsulta = {
  proveedores: Proveedor[];
  padron: { cargado: boolean; importado_en?: string | null; contribuyentes_aprox: number };
  consulta_sunat_url: string;
  uso: UsoDiario[];
  rucs_demo: { ruc: string; razon_social: string; estado: string; condicion: string; tipo_contribuyente: string }[];
};

type UsoDiario = {
  proveedor: string;
  dia: string;
  origen: "alta" | "prueba" | "cliente";
  consultas: number;
  exitos: number;
  no_encontrados: number;
  errores: number;
};

const ayuda: React.CSSProperties = { margin: 0, fontSize: "13px", color: "var(--color-warm-gray)" };
const h2: React.CSSProperties = { margin: "0 0 var(--spacing-8)", fontSize: "16px", fontWeight: 500 };

export const CATEGORIA_LABEL: Record<string, string> = {
  persona_juridica: "Persona jurídica",
  persona_natural_con_negocio: "Persona natural con negocio",
  persona_natural_sin_negocio: "Persona natural sin negocio (no puede facturar)",
  persona_natural_sin_determinar: "Persona natural (tipo no informado)",
  otro: "Otro (RUC 15/17): revisar",
};

function fecha(iso?: string | null) {
  if (!iso) return "—";
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "—" : d.toLocaleString("es-PE", { dateStyle: "medium", timeStyle: "short" });
}

export function ConsultaRUCPanel() {
  const [estado, setEstado] = useState<EstadoConsulta | null>(null);
  const [error, setError] = useState<string | undefined>();
  const [tokens, setTokens] = useState<Record<string, string>>({});
  const [guardando, setGuardando] = useState<string | null>(null);

  const [ruc, setRuc] = useState("");
  const [proveedor, setProveedor] = useState("");
  const [probando, setProbando] = useState(false);
  const [resultado, setResultado] = useState<{ resultado: VerificacionRUC; apta: boolean } | null>(null);
  const [errorPrueba, setErrorPrueba] = useState<string | undefined>();

  const load = useCallback(async () => {
    setError(undefined);
    try {
      setEstado(await apiFetch<EstadoConsulta>("/api/v1/plataforma/consulta-ruc"));
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo cargar la configuración");
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function guardar(
    p: Proveedor,
    cambio: {
      activo?: boolean;
      prioridad?: number;
      token?: string;
      cupo_mensual?: number;
      limite_diario?: number;
      reportado_total?: number;
      reportado_restante?: number;
    },
  ) {
    setGuardando(p.id);
    setError(undefined);
    try {
      await apiFetch(`/api/v1/plataforma/consulta-ruc/proveedores/${p.id}`, { method: "PATCH", body: cambio });
      if (cambio.token !== undefined) setTokens((t) => ({ ...t, [p.id]: "" }));
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo guardar");
    } finally {
      setGuardando(null);
    }
  }

  async function probar(e: FormEvent) {
    e.preventDefault();
    setProbando(true);
    setResultado(null);
    setErrorPrueba(undefined);
    try {
      setResultado(
        await apiFetch("/api/v1/plataforma/consulta-ruc/probar", {
          method: "POST",
          body: { ruc: ruc.replace(/\D/g, ""), proveedor },
        }),
      );
      void load();
    } catch (err) {
      setErrorPrueba(err instanceof ApiError ? err.message : "La consulta falló");
    } finally {
      setProbando(false);
    }
  }

  return (
    <>
      <h1 style={{ margin: "0 0 var(--spacing-4)", fontSize: "var(--text-heading-sm)", fontWeight: 400 }}>
        Consulta <span className="highlight-span">RUC</span>
      </h1>
      <p style={{ ...ayuda, marginBottom: "var(--spacing-16)" }}>
        SUNAT no ofrece una API pública de consulta RUC. Las solicitudes de alta se verifican con los proveedores activos,
        en orden de prioridad (menor primero), y si ninguno responde, con el padrón reducido descargado de SUNAT.
      </p>
      {error ? (
        <p role="alert" style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-error-text)" }}>
          {error}
        </p>
      ) : null}

      <Card style={{ padding: "var(--spacing-16)", boxShadow: "none", marginBottom: "var(--spacing-16)" }}>
        <h2 style={h2}>Padrón reducido de SUNAT (respaldo)</h2>
        {estado?.padron.cargado ? (
          <p style={{ margin: 0 }}>
            {estado.padron.contribuyentes_aprox.toLocaleString("es-PE")} contribuyentes · importado{" "}
            {fecha(estado.padron.importado_en)}
          </p>
        ) : (
          <p style={{ margin: 0, color: "var(--color-error-text)" }}>Sin padrón importado.</p>
        )}
        <p style={{ ...ayuda, marginTop: 4 }}>
          Es un archivo que publica SUNAT con todos los RUC; solo trae estado y condición. Conviene actualizarlo a diario.
        </p>
        <PadronCarga onTerminado={() => void load()} />
      </Card>

      <Card style={{ padding: "var(--spacing-16)", boxShadow: "none", marginBottom: "var(--spacing-16)" }}>
        <h2 style={h2}>Proveedores</h2>
        <div style={{ overflowX: "auto" }}>
          <table style={{ width: "100%", borderCollapse: "collapse" }}>
            <thead>
              <tr>
                <th style={thStyle}>Proveedor</th>
                <th style={thStyle}>Activo</th>
                <th style={thStyle}>Prioridad</th>
                <th style={thStyle}>Token</th>
                <th style={thStyle}>Uso y cupo</th>
              </tr>
            </thead>
            <tbody>
              {(estado?.proveedores ?? []).map((p) => (
                <tr key={p.id}>
                  <td style={tdStyle}>
                    <div style={{ fontWeight: 500 }}>{p.nombre}</div>
                    <div style={{ fontSize: "12px", color: "var(--color-warm-gray)", maxWidth: 280 }}>{p.datos}</div>
                    <div style={{ fontSize: "12px", display: "flex", gap: 8 }}>
                      {p.sitio ? (
                        <a href={p.sitio} target="_blank" rel="noreferrer" style={{ color: "var(--color-cyan-edge)" }}>
                          Obtener token
                        </a>
                      ) : null}
                      {p.docs ? (
                        <a href={p.docs} target="_blank" rel="noreferrer" style={{ color: "var(--color-cyan-edge)" }}>
                          Documentación
                        </a>
                      ) : null}
                    </div>
                  </td>
                  <td style={tdStyle}>
                    <input
                      type="checkbox"
                      checked={p.activo}
                      disabled={guardando === p.id || (!p.sin_token && !p.tiene_token && !p.activo)}
                      title={!p.sin_token && !p.tiene_token ? "Carga primero el token" : undefined}
                      onChange={(e) => void guardar(p, { activo: e.target.checked })}
                    />
                  </td>
                  <td style={tdStyle}>
                    <input
                      type="number"
                      min={0}
                      max={1000}
                      defaultValue={p.prioridad}
                      style={{ ...selectFieldStyle, width: 72 }}
                      onBlur={(e) => {
                        const v = Number(e.target.value);
                        if (Number.isInteger(v) && v !== p.prioridad) void guardar(p, { prioridad: v });
                      }}
                    />
                  </td>
                  <td style={tdStyle}>
                    {p.sin_token ? (
                      <span style={ayuda}>No usa token</span>
                    ) : (
                      <div style={{ display: "flex", gap: 6, alignItems: "center", flexWrap: "wrap" }}>
                        <span style={{ fontSize: "12px", color: "var(--color-warm-gray)", minWidth: 70 }}>
                          {p.tiene_token ? `••••${p.token_final ?? ""}` : "Sin token"}
                        </span>
                        <input
                          type="password"
                          autoComplete="off"
                          placeholder="Nuevo token"
                          value={tokens[p.id] ?? ""}
                          onChange={(e) => setTokens((t) => ({ ...t, [p.id]: e.target.value }))}
                          style={{ ...selectFieldStyle, width: 160 }}
                        />
                        <Button
                          type="button"
                          variant="ghost"
                          style={{ padding: "4px 10px" }}
                          disabled={guardando === p.id || !(tokens[p.id] ?? "").trim()}
                          onClick={() => void guardar(p, { token: tokens[p.id] })}
                        >
                          Guardar
                        </Button>
                        {p.tiene_token ? (
                          <Button
                            type="button"
                            variant="ghost"
                            style={{ padding: "4px 10px", color: "var(--color-error-text)" }}
                            disabled={guardando === p.id}
                            onClick={() => void guardar(p, { token: "", activo: false })}
                          >
                            Quitar
                          </Button>
                        ) : null}
                      </div>
                    )}
                  </td>
                  <td style={tdStyle}>
                    <UsoProveedor p={p} onCambio={(cambio) => void guardar(p, cambio)} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p style={{ ...ayuda, marginTop: 8 }}>
          Los tokens se guardan cifrados y nunca se vuelven a mostrar. El proveedor «Demo» solo responde los RUC de prueba
          de abajo: desactívalo en producción.
        </p>
      </Card>

      <UsoPorDia uso={estado?.uso ?? []} nombres={Object.fromEntries((estado?.proveedores ?? []).map((p) => [p.id, p.nombre]))} />

      <Card style={{ padding: "var(--spacing-16)", boxShadow: "none", marginBottom: "var(--spacing-16)" }}>
        <h2 style={h2}>Probar una consulta</h2>
        <form onSubmit={(e) => void probar(e)} style={{ display: "flex", gap: 8, alignItems: "flex-end", flexWrap: "wrap" }}>
          <div style={{ width: 180 }}>
            <Input label="RUC" inputMode="numeric" maxLength={11} value={ruc} onChange={(e) => setRuc(e.target.value)} required />
          </div>
          <label style={{ display: "flex", flexDirection: "column", gap: 4 }}>
            <span style={{ fontSize: "var(--text-body)", color: "var(--color-warm-gray)" }}>Fuente</span>
            <select value={proveedor} onChange={(e) => setProveedor(e.target.value)} style={selectFieldStyle}>
              <option value="">Cadena completa (como en el alta)</option>
              {(estado?.proveedores ?? []).map((p) => (
                <option key={p.id} value={p.id}>
                  {p.nombre}
                </option>
              ))}
              <option value="padron">Padrón local</option>
            </select>
          </label>
          <Button type="submit" disabled={probando}>
            {probando ? "Consultando…" : "Consultar"}
          </Button>
          {estado ? (
            <a
              href={estado.consulta_sunat_url}
              target="_blank"
              rel="noreferrer"
              style={{ color: "var(--color-cyan-edge)", fontSize: "13px", alignSelf: "center" }}
            >
              Abrir Consulta RUC de SUNAT
            </a>
          ) : null}
        </form>
        {errorPrueba ? (
          <p role="alert" style={{ margin: "8px 0 0", color: "var(--color-error-text)" }}>
            {errorPrueba}
          </p>
        ) : null}
        {resultado ? <ResultadoRUC v={resultado.resultado} apta={resultado.apta} /> : null}
      </Card>

      <Card style={{ padding: "var(--spacing-16)", boxShadow: "none" }}>
        <h2 style={h2}>RUC de prueba (ficticios)</h2>
        <p style={{ ...ayuda, marginBottom: 8 }}>
          Tienen dígito verificador válido y no existen en SUNAT. Los responde el proveedor «Demo» si está activo.
        </p>
        <table style={{ width: "100%", borderCollapse: "collapse" }}>
          <thead>
            <tr>
              <th style={thStyle}>RUC</th>
              <th style={thStyle}>Nombre</th>
              <th style={thStyle}>Estado / condición</th>
              <th style={thStyle}>Tipo</th>
            </tr>
          </thead>
          <tbody>
            {(estado?.rucs_demo ?? []).map((r) => (
              <tr key={r.ruc}>
                <td style={tdStyle}>
                  <code>{r.ruc}</code>
                </td>
                <td style={tdStyle}>{r.razon_social}</td>
                <td style={tdStyle}>
                  {r.estado} · {r.condicion}
                </td>
                <td style={tdStyle}>{r.tipo_contribuyente}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
    </>
  );
}

const panelProveedor: Record<string, string> = {
  apiperu: "https://app.apiperu.dev",
  factiliza: "https://app.factiliza.com",
  zodipe: "https://zodipe.com/cuenta",
};

type CambioUso = { cupo_mensual?: number; limite_diario?: number; reportado_total?: number; reportado_restante?: number };

function CampoLimite({ etiqueta, valor, onGuardar }: { etiqueta: string; valor: number; onGuardar: (v: number) => void }) {
  return (
    <label style={{ display: "flex", gap: 4, alignItems: "center", marginTop: 4, color: "var(--color-warm-gray)" }}>
      <span style={{ minWidth: 92 }}>{etiqueta}</span>
      <input
        type="number"
        min={0}
        defaultValue={valor || ""}
        placeholder="sin límite"
        style={{ ...selectFieldStyle, width: 90, padding: "2px 6px" }}
        onBlur={(e) => {
          const v = e.target.value === "" ? 0 : Number(e.target.value);
          if (Number.isInteger(v) && v >= 0 && v !== valor) onGuardar(v);
        }}
      />
    </label>
  );
}

function Barra({ usado, tope, agotado }: { usado: number; tope: number; agotado: boolean }) {
  const pct = tope > 0 ? Math.min(100, Math.round((usado / tope) * 100)) : 0;
  const color = agotado ? "var(--color-error-text)" : pct >= 80 ? "var(--color-warning-text)" : "var(--color-cyan-edge)";
  return (
    <div style={{ height: 6, background: "var(--color-stone-border)", borderRadius: 3, margin: "3px 0" }}>
      <div style={{ width: `${pct}%`, height: "100%", background: color, borderRadius: 3 }} />
    </div>
  );
}

function UsoProveedor({ p, onCambio }: { p: Proveedor; onCambio: (cambio: CambioUso) => void }) {
  const cupo = p.cupo_mensual ?? 0;
  const diario = p.limite_diario ?? 0;
  const rep = p.cupo_reportado;
  const [anotando, setAnotando] = useState(false);
  const [total, setTotal] = useState("");
  const [restante, setRestante] = useState("");
  const esDemo = p.id === "demo";
  return (
    <div style={{ fontSize: "12px", minWidth: 240 }}>
      <div>
        Hoy <strong>{p.consultas_hoy}</strong>
        {diario > 0 ? ` de ${diario}` : ""} · Mes <strong>{p.consultas_mes}</strong>
        {cupo > 0 ? ` de ${cupo}` : ""} · Total {p.consultas}
      </div>
      {diario > 0 ? <Barra usado={p.consultas_hoy} tope={diario} agotado={p.limite_diario_alcanzado} /> : null}
      {cupo > 0 ? <Barra usado={p.consultas_mes} tope={cupo} agotado={p.cupo_agotado} /> : null}
      {p.limite_diario_alcanzado ? (
        <div style={{ color: "var(--color-error-text)" }}>Límite de hoy alcanzado: se retoma mañana</div>
      ) : null}
      {p.cupo_agotado ? (
        <div style={{ color: "var(--color-error-text)" }}>Cupo del mes agotado: se retoma el próximo mes</div>
      ) : null}
      <CampoLimite etiqueta="Límite diario" valor={diario} onGuardar={(v) => onCambio({ limite_diario: v })} />
      <CampoLimite etiqueta="Cupo mensual" valor={cupo} onGuardar={(v) => onCambio({ cupo_mensual: v })} />

      {!esDemo ? (
        <div style={{ marginTop: 6, paddingTop: 6, borderTop: "1px solid var(--color-stone-border)" }}>
          <div style={{ fontWeight: 600 }}>Consumo según {p.nombre}</div>
          {rep ? (
            <>
              <div>
                Restan <strong>{rep.restante_estimado}</strong>
                {rep.total ? ` de ${rep.total}` : ""}
                {rep.restante_estimado !== rep.restante ? ` (informó ${rep.restante})` : ""}
              </div>
              {rep.total ? <Barra usado={rep.total - rep.restante_estimado} tope={rep.total} agotado={rep.restante_estimado === 0} /> : null}
              <div style={{ color: "var(--color-warm-gray)" }}>
                {rep.fuente === "cabeceras" ? "Lo informa su API en cada consulta" : "Anotado desde su web"} · {fecha(rep.en)}
              </div>
            </>
          ) : (
            <div style={{ color: "var(--color-warm-gray)" }}>
              {p.id === "zodipe" ? "Se actualiza solo con la próxima consulta." : "Su API no informa el consumo: anótalo desde su panel web."}
            </div>
          )}
          {p.id !== "zodipe" ? (
            anotando ? (
              <div style={{ display: "flex", gap: 4, flexWrap: "wrap", marginTop: 4 }}>
                <input type="number" min={0} placeholder="Plan" value={total} onChange={(e) => setTotal(e.target.value)}
                  style={{ ...selectFieldStyle, width: 70, padding: "2px 6px" }} />
                <input type="number" min={0} placeholder="Restan" value={restante} onChange={(e) => setRestante(e.target.value)}
                  style={{ ...selectFieldStyle, width: 70, padding: "2px 6px" }} />
                <button type="button" style={{ fontSize: 12 }} disabled={restante === ""}
                  onClick={() => {
                    onCambio({ reportado_restante: Number(restante), ...(total ? { reportado_total: Number(total) } : {}) });
                    setAnotando(false);
                  }}>Guardar</button>
                <button type="button" style={{ fontSize: 12 }} onClick={() => setAnotando(false)}>Cancelar</button>
              </div>
            ) : (
              <div style={{ display: "flex", gap: 8, marginTop: 4 }}>
                <button type="button" style={{ fontSize: 12 }} onClick={() => setAnotando(true)}>Anotar consumo</button>
                <a href={panelProveedor[p.id] ?? p.sitio} target="_blank" rel="noreferrer" style={{ fontSize: 12 }}>Abrir su panel</a>
              </div>
            )
          ) : null}
        </div>
      ) : null}

      <div style={{ color: "var(--color-warm-gray)", marginTop: 4 }}>
        Errores {p.errores} · último uso {fecha(p.ultimo_uso)}
      </div>
      {p.ultimo_error ? <div style={{ color: "var(--color-error-text)", maxWidth: 260 }}>{p.ultimo_error}</div> : null}
    </div>
  );
}

function UsoPorDia({ uso, nombres }: { uso: UsoDiario[]; nombres: Record<string, string> }) {
  const [origen, setOrigen] = useState<"" | "alta" | "prueba" | "cliente">("");
  const filas = uso.filter((u) => !origen || u.origen === origen);
  // Agrupa por día y proveedor (suma ambos orígenes si no se filtra).
  const clave = (u: UsoDiario) => `${u.dia}|${u.proveedor}`;
  const agrupado = new Map<string, UsoDiario>();
  for (const u of filas) {
    const k = clave(u);
    const prev = agrupado.get(k);
    agrupado.set(
      k,
      prev
        ? {
            ...prev,
            consultas: prev.consultas + u.consultas,
            exitos: prev.exitos + u.exitos,
            no_encontrados: prev.no_encontrados + u.no_encontrados,
            errores: prev.errores + u.errores,
          }
        : { ...u },
    );
  }
  const lista = [...agrupado.values()];
  const total = lista.reduce((a, u) => a + u.consultas, 0);
  return (
    <Card style={{ padding: "var(--spacing-16)", boxShadow: "none", marginBottom: "var(--spacing-16)" }}>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
        <h2 style={{ ...h2, margin: 0 }}>Consultas de los últimos 30 días ({total})</h2>
        <select value={origen} onChange={(e) => setOrigen(e.target.value as "" | "alta" | "prueba" | "cliente")} style={selectFieldStyle}>
          <option value="">Todas</option>
          <option value="alta">Solo altas de empresas</option>
          <option value="cliente">Solo clientes (DNI/RUC en Caja y Clientes)</option>
          <option value="prueba">Solo pruebas del panel</option>
        </select>
      </div>
      {lista.length === 0 ? (
        <p style={{ ...ayuda, marginTop: 8 }}>Todavía no hay consultas.</p>
      ) : (
        <div style={{ overflowX: "auto", maxHeight: 320, marginTop: 8 }}>
          <table style={{ width: "100%", borderCollapse: "collapse" }}>
            <thead>
              <tr>
                <th style={thStyle}>Día</th>
                <th style={thStyle}>Fuente</th>
                <th style={thStyle}>Consultas</th>
                <th style={thStyle}>Encontrados</th>
                <th style={thStyle}>No existen</th>
                <th style={thStyle}>Errores</th>
              </tr>
            </thead>
            <tbody>
              {lista.map((u) => (
                <tr key={clave(u)}>
                  <td style={tdStyle}>{u.dia}</td>
                  <td style={tdStyle}>{u.proveedor === "padron" ? "Padrón local" : nombres[u.proveedor] ?? u.proveedor}</td>
                  <td style={tdStyle}>{u.consultas}</td>
                  <td style={tdStyle}>{u.exitos}</td>
                  <td style={tdStyle}>{u.no_encontrados}</td>
                  <td style={{ ...tdStyle, color: u.errores ? "var(--color-error-text)" : undefined }}>{u.errores}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <p style={{ ...ayuda, marginTop: 8 }}>
        Cuenta nuestras llamadas por día de Lima. El cupo real lo fija cada proveedor en su panel; ajusta aquí el cupo mensual
        para que el alta deje de usar un proveedor antes de agotarlo.
      </p>
    </Card>
  );
}

function ResultadoRUC({ v, apta }: { v: VerificacionRUC; apta: boolean }) {
  if (!v.encontrado) {
    return <p style={{ margin: "12px 0 0", color: "var(--color-error-text)" }}>No existe en SUNAT (fuente: {v.fuente}).</p>;
  }
  const fila = (k: string, val?: string) =>
    val ? (
      <tr key={k}>
        <td style={{ ...tdStyle, color: "var(--color-warm-gray)", width: 180 }}>{k}</td>
        <td style={tdStyle}>{val}</td>
      </tr>
    ) : null;
  return (
    <div style={{ marginTop: 12 }}>
      <p style={{ margin: "0 0 6px", fontWeight: 500, color: apta ? "var(--color-cyan-edge)" : "var(--color-error-text)" }}>
        {apta ? "Apto para darse de alta" : "No apto para facturar"}
      </p>
      <table style={{ borderCollapse: "collapse" }}>
        <tbody>
          {fila("Fuente", v.fuente)}
          {fila("Razón social", v.razon_social)}
          {fila("Estado", v.estado)}
          {fila("Condición", v.condicion)}
          {fila("Tipo de contribuyente", v.tipo_contribuyente)}
          {fila("Categoría", v.categoria ? CATEGORIA_LABEL[v.categoria] ?? v.categoria : undefined)}
          {fila("Actividades", v.actividades?.join("; "))}
          {fila("Dirección", v.direccion)}
        </tbody>
      </table>
    </div>
  );
}
