"use client";

import { FormEvent, useEffect, useState } from "react";
import { Button, Card, Input } from "@/components/ui";
import { ApiError, apiFetch } from "@/lib/api";
import { REGIMENES, rucValido, type EmpresaAdmin } from "@/lib/empresa";
import { selectFieldStyle } from "./table-styles";

type Campos = Pick<EmpresaAdmin, "ruc" | "razon_social" | "domicilio_fiscal" | "regimen">;

const tituloStyle: React.CSSProperties = {
  margin: 0,
  fontSize: "var(--text-subheading)",
  fontFamily: "var(--font-family-display)",
  fontWeight: "var(--font-weight-regular)",
};
const ayudaStyle: React.CSSProperties = { margin: 0, fontSize: "13px", color: "var(--color-warm-gray)" };
const labelTextStyle: React.CSSProperties = {
  fontSize: "var(--text-body)",
  color: "var(--color-warm-gray)",
  fontWeight: "var(--font-weight-medium)",
};

function camposDe(e: EmpresaAdmin): Campos {
  return { ruc: e.ruc, razon_social: e.razon_social, domicilio_fiscal: e.domicilio_fiscal, regimen: e.regimen };
}

function mensaje(err: unknown): string {
  if (!(err instanceof ApiError)) return "No se pudo guardar.";
  const motivo = err.message.replace(/^(datos invalidos|operacion no permitida):\s*/i, "");
  return motivo.charAt(0).toUpperCase() + motivo.slice(1) + (/[.!?]$/.test(motivo) ? "" : ".");
}

export function EmpresaAdminForm() {
  const [empresa, setEmpresa] = useState<EmpresaAdmin | null>(null);
  const [campos, setCampos] = useState<Campos | null>(null);
  const [cargaError, setCargaError] = useState<string | undefined>();
  const [aviso, setAviso] = useState<{ tipo: "ok" | "error"; texto: string } | null>(null);
  const [guardando, setGuardando] = useState(false);

  useEffect(() => {
    apiFetch<EmpresaAdmin>("/api/v1/empresas/me")
      .then((e) => {
        setEmpresa(e);
        setCampos(camposDe(e));
      })
      .catch((err) => setCargaError(mensaje(err)));
  }, []);

  if (cargaError) return <p role="alert" style={{ color: "var(--color-error-text)" }}>{cargaError}</p>;
  if (!empresa || !campos) return <p style={ayudaStyle}>Cargando…</p>;

  const original = camposDe(empresa);
  const cambios = (Object.keys(campos) as (keyof Campos)[]).filter((k) => campos[k].trim() !== original[k]);
  const errores = {
    ruc: campos.ruc !== original.ruc && !rucValido(campos.ruc.trim()) ? "RUC no válido: 11 dígitos con dígito verificador correcto." : undefined,
    razon_social: !campos.razon_social.trim() ? "La razón social es obligatoria." : undefined,
    domicilio_fiscal: !campos.domicilio_fiscal.trim() ? "El domicilio fiscal es obligatorio." : undefined,
  };
  const hayErrores = Object.values(errores).some(Boolean);
  const regimenConocido = REGIMENES.some((r) => r.valor === campos.regimen);

  function set<K extends keyof Campos>(k: K, v: string) {
    setCampos((c) => (c ? { ...c, [k]: v } : c));
    setAviso(null);
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (!campos || cambios.length === 0 || hayErrores) return;
    setGuardando(true);
    setAviso(null);
    // Solo se envía lo que cambió: así no se "toca" el RUC si quedó fijo.
    const body = Object.fromEntries(cambios.map((k) => [k, campos[k].trim()]));
    try {
      const actualizada = await apiFetch<EmpresaAdmin>("/api/v1/empresas/me", { method: "PATCH", body });
      setEmpresa(actualizada);
      setCampos(camposDe(actualizada));
      setAviso({ tipo: "ok", texto: "Datos de la empresa guardados." });
    } catch (err) {
      setAviso({ tipo: "error", texto: mensaje(err) });
    } finally {
      setGuardando(false);
    }
  }

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-16)", maxWidth: "720px" }}>
      <div>
        <h1 style={tituloStyle}>Empresa</h1>
        <p style={ayudaStyle}>
          Datos del emisor que aparecen en las boletas y facturas. Registrada el{" "}
          {new Date(empresa.creado_en).toLocaleDateString("es-PE")} · {empresa.activa ? "Activa" : "Inactiva"}
        </p>
      </div>
      <Card>
        <form onSubmit={onSubmit} style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-12)" }}>
          <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)" }}>
            <Input
              label="RUC"
              value={campos.ruc}
              inputMode="numeric"
              maxLength={11}
              disabled={!empresa.ruc_editable}
              style={
                empresa.ruc_editable
                  ? undefined
                  : { background: "var(--color-stone-canvas)", color: "var(--color-warm-gray)", cursor: "not-allowed" }
              }
              error={errores.ruc}
              onChange={(e) => set("ruc", e.target.value.replace(/\D/g, ""))}
            />
            <p style={ayudaStyle}>
              {empresa.ruc_editable
                ? "Aún no emitiste comprobantes: puedes corregir el RUC. Después de la primera emisión queda fijo."
                : "Ya emitiste comprobantes con este RUC, por eso no se puede cambiar."}
            </p>
          </div>
          <Input
            label="Razón social"
            value={campos.razon_social}
            maxLength={200}
            error={errores.razon_social}
            onChange={(e) => set("razon_social", e.target.value)}
          />
          <Input
            label="Domicilio fiscal"
            value={campos.domicilio_fiscal}
            maxLength={250}
            error={errores.domicilio_fiscal}
            onChange={(e) => set("domicilio_fiscal", e.target.value)}
          />
          <label style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)" }}>
            <span style={labelTextStyle}>Régimen tributario</span>
            <select value={campos.regimen} onChange={(e) => set("regimen", e.target.value)} style={selectFieldStyle}>
              {!regimenConocido ? <option value={campos.regimen}>Sin definir</option> : null}
              {REGIMENES.map((r) => (
                <option key={r.valor} value={r.valor}>
                  {r.nombre}
                </option>
              ))}
            </select>
          </label>
          {!empresa.ruc_editable && (cambios.includes("razon_social") || cambios.includes("domicilio_fiscal")) ? (
            <p
              style={{
                margin: 0,
                padding: "var(--spacing-8) var(--spacing-12)",
                borderRadius: "var(--radius-inputs)",
                background: "var(--color-warning-bg)",
                color: "var(--color-warning-text)",
                fontSize: "13px",
              }}
            >
              Ojo: los PDF y XML que vuelvas a descargar de comprobantes ya emitidos también mostrarán los datos nuevos.
            </p>
          ) : null}
          {aviso ? (
            <p
              role={aviso.tipo === "error" ? "alert" : "status"}
              style={{ margin: 0, color: aviso.tipo === "error" ? "var(--color-error-text)" : "var(--color-ink-black)" }}
            >
              {aviso.texto}
            </p>
          ) : null}
          <div style={{ display: "flex", gap: "var(--spacing-8)" }}>
            <Button type="submit" disabled={guardando || cambios.length === 0 || hayErrores}>
              {guardando ? "Guardando…" : "Guardar cambios"}
            </Button>
            <Button
              type="button"
              variant="ghost"
              disabled={guardando || cambios.length === 0}
              onClick={() => {
                setCampos(original);
                setAviso(null);
              }}
            >
              Descartar
            </Button>
          </div>
        </form>
      </Card>
    </div>
  );
}
