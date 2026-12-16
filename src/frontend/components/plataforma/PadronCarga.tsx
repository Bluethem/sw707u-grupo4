"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui";
import { ApiError, apiFetch, getApiBaseUrl } from "@/lib/api";
import { getToken } from "@/lib/auth";

type Tarea = {
  estado: "inactivo" | "descargando" | "importando" | "listo" | "error";
  origen?: "sunat" | "archivo";
  archivo?: string;
  iniciado_en?: string;
  terminado_en?: string;
  bytes: number;
  bytes_total: number;
  registros: number;
  error?: string;
};

const ayuda: React.CSSProperties = { margin: 0, fontSize: 13, color: "var(--color-warm-gray)" };

function mb(n: number) {
  return `${(n / 1024 / 1024).toLocaleString("es-PE", { maximumFractionDigits: 0 })} MB`;
}

function Barra({ valor }: { valor: number | null }) {
  return (
    <div style={{ height: 8, borderRadius: 4, background: "var(--color-stone-border)", overflow: "hidden" }}>
      <div
        style={{
          height: "100%",
          width: valor === null ? "35%" : `${Math.min(100, Math.max(2, valor * 100))}%`,
          background: "var(--color-cyan-edge)",
          transition: "width 0.3s ease",
        }}
      />
    </div>
  );
}

/** Actualiza el padrón desde la web: el servidor lo baja de SUNAT o se sube el archivo. */
export function PadronCarga({ onTerminado }: { onTerminado: () => void }) {
  const [tarea, setTarea] = useState<Tarea | null>(null);
  const [subida, setSubida] = useState<{ nombre: string; enviados: number; total: number } | null>(null);
  const [error, setError] = useState<string | undefined>();
  const input = useRef<HTMLInputElement>(null);
  const ultimoEstado = useRef<string | undefined>(undefined);

  const leer = useCallback(async () => {
    try {
      const t = await apiFetch<Tarea>("/api/v1/plataforma/padron");
      setTarea(t);
      if (ultimoEstado.current && ultimoEstado.current !== t.estado && t.estado === "listo") onTerminado();
      ultimoEstado.current = t.estado;
    } catch {
      /* el panel ya muestra errores de carga */
    }
  }, [onTerminado]);

  const enCurso = tarea?.estado === "descargando" || tarea?.estado === "importando";

  useEffect(() => {
    void leer();
  }, [leer]);

  useEffect(() => {
    if (!enCurso) return;
    const id = window.setInterval(() => void leer(), 2000);
    return () => window.clearInterval(id);
  }, [enCurso, leer]);

  async function descargar() {
    setError(undefined);
    try {
      setTarea(await apiFetch<Tarea>("/api/v1/plataforma/padron/descargar", { method: "POST" }));
      ultimoEstado.current = "descargando";
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo iniciar la descarga");
    }
  }

  function subir(archivo: File | undefined) {
    if (!archivo) return;
    setError(undefined);
    const nombre = archivo.name;
    if (!/\.(zip|txt)$/i.test(nombre)) {
      setError("Elige el padrón reducido de SUNAT en .zip o .txt");
      return;
    }
    // XMLHttpRequest para mostrar el avance de la subida (fetch no lo informa).
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `${getApiBaseUrl()}/api/v1/plataforma/padron/subir`);
    const token = getToken();
    if (token) xhr.setRequestHeader("Authorization", `Bearer ${token}`);
    xhr.setRequestHeader("Content-Type", "application/octet-stream");
    xhr.setRequestHeader("X-Archivo", nombre);
    xhr.upload.onprogress = (ev) => setSubida({ nombre, enviados: ev.loaded, total: ev.total || archivo.size });
    xhr.onload = () => {
      setSubida(null);
      if (input.current) input.current.value = "";
      if (xhr.status === 202) {
        setTarea(JSON.parse(xhr.responseText) as Tarea);
        ultimoEstado.current = "importando";
        return;
      }
      let msg = `No se pudo subir el archivo (HTTP ${xhr.status})`;
      try {
        msg = (JSON.parse(xhr.responseText) as { error?: string }).error ?? msg;
      } catch {
        /* respuesta no JSON */
      }
      setError(msg);
    };
    xhr.onerror = () => {
      setSubida(null);
      setError("Se perdió la conexión durante la subida");
    };
    setSubida({ nombre, enviados: 0, total: archivo.size });
    xhr.send(archivo);
  }

  const ocupado = enCurso || subida !== null;

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 10, marginTop: 12 }}>
      <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
        <Button type="button" disabled={ocupado} onClick={() => void descargar()}>
          Actualizar desde SUNAT
        </Button>
        <Button type="button" variant="ghost" disabled={ocupado} onClick={() => input.current?.click()}>
          Subir archivo (.zip o .txt)
        </Button>
        <input
          ref={input}
          type="file"
          accept=".zip,.txt"
          hidden
          onChange={(e) => subir(e.target.files?.[0])}
        />
      </div>
      <p style={ayuda}>
        &quot;Actualizar desde SUNAT&quot; hace que el servidor descargue el archivo oficial (~380 MB) y lo importe; tarda
        unos minutos. Si ya lo tienes descargado de{" "}
        <a href="https://www2.sunat.gob.pe/padron_reducido_ruc.zip" target="_blank" rel="noreferrer">
          www2.sunat.gob.pe/padron_reducido_ruc.zip
        </a>
        , súbelo. Mientras se importa, las consultas siguen usando el padrón anterior.
      </p>

      {subida ? (
        <div>
          <p style={{ margin: "0 0 4px", fontSize: 13 }}>
            Subiendo {subida.nombre}: {mb(subida.enviados)} de {mb(subida.total)}
          </p>
          <Barra valor={subida.total ? subida.enviados / subida.total : null} />
        </div>
      ) : null}

      {tarea && tarea.estado === "descargando" ? (
        <div>
          <p style={{ margin: "0 0 4px", fontSize: 13 }}>
            Descargando de SUNAT: {mb(tarea.bytes)}
            {tarea.bytes_total > 0 ? ` de ${mb(tarea.bytes_total)}` : ""}
          </p>
          <Barra valor={tarea.bytes_total > 0 ? tarea.bytes / tarea.bytes_total : null} />
        </div>
      ) : null}
      {tarea && tarea.estado === "importando" ? (
        <div>
          <p style={{ margin: "0 0 4px", fontSize: 13 }}>
            Importando: {tarea.registros.toLocaleString("es-PE")} contribuyentes leídos (son unos 18 millones)…
          </p>
          <Barra valor={Math.min(0.99, tarea.registros / 18_600_000)} />
        </div>
      ) : null}
      {tarea && tarea.estado === "listo" && tarea.terminado_en ? (
        <p role="status" style={{ margin: 0, fontSize: 13 }}>
          Última actualización desde la web: {tarea.registros.toLocaleString("es-PE")} contribuyentes (
          {tarea.origen === "sunat" ? "descargado de SUNAT" : tarea.archivo}).
        </p>
      ) : null}
      {tarea && tarea.estado === "error" ? (
        <p role="alert" style={{ margin: 0, fontSize: 13, color: "var(--color-error-text)" }}>
          La última actualización falló: {tarea.error}. El padrón anterior sigue activo.
        </p>
      ) : null}
      {error ? (
        <p role="alert" style={{ margin: 0, fontSize: 13, color: "var(--color-error-text)" }}>
          {error}
        </p>
      ) : null}
    </div>
  );
}
