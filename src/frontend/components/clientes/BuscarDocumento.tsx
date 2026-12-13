"use client";

import { useState } from "react";
import { Button, Input } from "@/components/ui";
import { ApiError, apiFetch } from "@/lib/api";
import type { ClienteItem } from "@/lib/caja-types";

export type DocumentoConsultado = {
  tipo_doc: "DNI" | "RUC";
  numero: string;
  encontrado: boolean;
  nombre?: string;
  direccion?: string;
  estado?: string;
  condicion?: string;
  fuente: string;
  apto_factura: boolean;
  aviso?: string;
  cliente?: ClienteItem;
};

const FUENTES: Record<string, string> = {
  padron_sunat: "padrón de SUNAT",
  factiliza: "Factiliza",
  apiperu: "ApiPeruDev",
  zodipe: "Zodipe",
  demo: "proveedor demo",
  clientes: "tus clientes",
};

type Props = {
  tipoDoc: "DNI" | "RUC";
  numero: string;
  onNumero: (v: string) => void;
  /** Se llama con el nombre y la dirección encontrados para completar el formulario. */
  onEncontrado: (d: DocumentoConsultado) => void;
  /** Si el cliente ya existe en la empresa (opcional: p. ej. para usarlo en Caja). */
  onExistente?: (c: ClienteItem) => void;
};

/** Número de documento con botón "Buscar": trae nombre/razón social y dirección. */
export function BuscarDocumento({ tipoDoc, numero, onNumero, onEncontrado, onExistente }: Props) {
  const [buscando, setBuscando] = useState(false);
  const [res, setRes] = useState<DocumentoConsultado | null>(null);
  const [error, setError] = useState<string | undefined>();

  const largo = tipoDoc === "DNI" ? 8 : 11;
  const listo = new RegExp(`^\\d{${largo}}$`).test(numero.trim());

  async function buscar() {
    setError(undefined);
    setRes(null);
    setBuscando(true);
    try {
      const d = await apiFetch<DocumentoConsultado>(
        `/api/v1/clientes/consulta-documento?tipo_doc=${tipoDoc}&numero=${encodeURIComponent(numero.trim())}`,
      );
      setRes(d);
      if (d.encontrado) onEncontrado(d);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se pudo consultar el documento");
    } finally {
      setBuscando(false);
    }
  }

  const alerta = res !== null && (!res.encontrado || (res.tipo_doc === "RUC" && !res.apto_factura));

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
      <div style={{ display: "flex", gap: 8, alignItems: "flex-end" }}>
        <div style={{ flex: 1 }}>
          <Input
            label="Número"
            value={numero}
            inputMode="numeric"
            maxLength={largo}
            onChange={(ev) => {
              onNumero(ev.target.value.replace(/\D/g, ""));
              setRes(null);
              setError(undefined);
            }}
            onKeyDown={(ev) => {
              if (ev.key === "Enter" && listo) {
                ev.preventDefault();
                void buscar();
              }
            }}
            required
          />
        </div>
        <Button type="button" variant="ghost" disabled={!listo || buscando} onClick={() => void buscar()}>
          {buscando ? "Buscando…" : "Buscar"}
        </Button>
      </div>
      {res ? (
        <p
          role={alerta ? "alert" : "status"}
          style={{ margin: 0, fontSize: 13, color: alerta ? "var(--color-error-text)" : "var(--color-warm-gray)" }}
        >
          {res.encontrado
            ? `${res.nombre}${res.estado ? ` · ${res.estado} / ${res.condicion}` : ""} (según ${FUENTES[res.fuente] ?? res.fuente})`
            : null}
          {res.aviso ? `${res.encontrado ? " — " : ""}${res.aviso}` : null}
          {res.cliente && onExistente ? (
            <>
              {" "}
              <button
                type="button"
                onClick={() => onExistente(res.cliente as ClienteItem)}
                style={{
                  border: 0,
                  background: "none",
                  padding: 0,
                  color: "var(--color-cyan-edge)",
                  cursor: "pointer",
                  font: "inherit",
                  textDecoration: "underline",
                }}
              >
                Usar este cliente
              </button>
            </>
          ) : null}
        </p>
      ) : null}
      {error ? <p style={{ margin: 0, fontSize: 13, color: "var(--color-warm-gray)" }}>{error}</p> : null}
      {!res && !error ? (
        <p style={{ margin: 0, fontSize: 12, color: "var(--color-ash-gray)" }}>
          {tipoDoc === "RUC"
            ? "Buscar completa la razón social y la dirección, y avisa si el RUC está de baja o no habido."
            : "Buscar completa el nombre. Es opcional: en boletas menores a S/ 700 el DNI no es obligatorio."}
        </p>
      ) : null}
    </div>
  );
}
