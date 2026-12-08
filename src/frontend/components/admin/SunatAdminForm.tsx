"use client";

import { FormEvent, useEffect, useState } from "react";
import { Button, Card, Input } from "@/components/ui";
import { ApiError, apiFetch } from "@/lib/api";
import { deleteSunat, getSunat, saveSunat, type SunatEstado, type SunatGuardarInput } from "@/lib/sunat";
import { selectFieldStyle } from "./table-styles";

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

function mensaje(err: unknown): string {
  if (!(err instanceof ApiError)) return "No se pudo guardar.";
  const motivo = err.message.replace(/^credenciales SUNAT invalidas:\s*/i, "");
  return motivo.charAt(0).toUpperCase() + motivo.slice(1) + (/[.!?]$/.test(motivo) ? "" : ".");
}

function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const result = String(reader.result ?? "");
      const comma = result.indexOf(",");
      resolve(comma >= 0 ? result.slice(comma + 1) : result);
    };
    reader.onerror = () => reject(reader.error ?? new Error("No se pudo leer el archivo"));
    reader.readAsDataURL(file);
  });
}

type FormState = {
  ruc: string;
  solUser: string;
  solPassword: string;
  certPassword: string;
  env: string;
  minInterval: string;
  maxEnvios: string;
  activo: boolean;
};

export function SunatAdminForm() {
  const [estado, setEstado] = useState<SunatEstado | null>(null);
  const [form, setForm] = useState<FormState | null>(null);
  const [certFile, setCertFile] = useState<File | null>(null);
  const [cargaError, setCargaError] = useState<string>();
  const [aviso, setAviso] = useState<{ tipo: "ok" | "error"; texto: string } | null>(null);
  const [guardando, setGuardando] = useState(false);

  useEffect(() => {
    Promise.all([getSunat(), apiFetch<{ ruc: string }>("/api/v1/empresas/me")])
      .then(([sunat, empresa]) => {
        setEstado(sunat);
        setForm({
          ruc: sunat.ruc ?? empresa.ruc,
          solUser: sunat.sol_user ?? "",
          solPassword: "",
          certPassword: "",
          env: sunat.env ?? "beta",
          minInterval: String(sunat.min_interval_seconds ?? 30),
          maxEnvios: String(sunat.max_envios_dia ?? 200),
          activo: sunat.configurado ? sunat.activo : true,
        });
      })
      .catch((err) => setCargaError(mensaje(err)));
  }, []);

  if (cargaError) return <p role="alert" style={{ color: "var(--color-error-text)" }}>{cargaError}</p>;
  if (!form || !estado) return <p style={ayudaStyle}>Cargando…</p>;

  function set<K extends keyof FormState>(k: K, v: FormState[K]) {
    setForm((f) => (f ? { ...f, [k]: v } : f));
    setAviso(null);
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (!form || !estado) return;
    if (!estado.configurado && !certFile) {
      setAviso({ tipo: "error", texto: "Selecciona el certificado .pfx o .p12." });
      return;
    }
    setGuardando(true);
    setAviso(null);
    try {
      const input: SunatGuardarInput = {
        ruc: form.ruc.trim(),
        sol_user: form.solUser.trim(),
        env: form.env,
        min_interval_seconds: Number(form.minInterval) || 30,
        max_envios_dia: Number(form.maxEnvios) || 200,
        activo: form.activo,
      };
      if (form.solPassword) input.sol_password = form.solPassword;
      if (form.certPassword) input.cert_password = form.certPassword;
      if (certFile) input.cert_pfx_base64 = await fileToBase64(certFile);

      const actualizado = await saveSunat(input);
      setEstado(actualizado);
      setForm((f) => (f ? { ...f, solPassword: "", certPassword: "" } : f));
      setCertFile(null);
      setAviso({ tipo: "ok", texto: "Credenciales SUNAT guardadas." });
    } catch (err) {
      setAviso({ tipo: "error", texto: mensaje(err) });
    } finally {
      setGuardando(false);
    }
  }

  async function onDelete() {
    if (!confirm("¿Eliminar las credenciales SUNAT de esta empresa?")) return;
    setGuardando(true);
    setAviso(null);
    try {
      await deleteSunat();
      const limpio = await getSunat();
      setEstado(limpio);
      setForm((f) => (f ? { ...f, solUser: "", solPassword: "", certPassword: "" } : f));
      setCertFile(null);
      setAviso({ tipo: "ok", texto: "Credenciales eliminadas." });
    } catch (err) {
      setAviso({ tipo: "error", texto: mensaje(err) });
    } finally {
      setGuardando(false);
    }
  }

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-16)", maxWidth: "720px" }}>
      <div>
        <h1 style={tituloStyle}>Credenciales SUNAT</h1>
        <p style={ayudaStyle}>
          Datos con los que esta empresa firma y envía comprobantes a SUNAT. El certificado y las claves se guardan cifrados y nunca se muestran de nuevo.
        </p>
      </div>
      <Card>
        <form onSubmit={onSubmit} style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-12)" }}>
          <p style={{ margin: 0, fontSize: "13px", color: estado.configurado ? "var(--color-ink-black)" : "var(--color-warm-gray)" }}>
            {estado.configurado
              ? `Configurado · ${estado.env ?? "beta"} · ${estado.certificado_cargado ? "certificado cargado" : "sin certificado"} · ${estado.activo ? "activo" : "inactivo"}`
              : "Aún no configurado. Se usará el modo fake hasta que guardes credenciales."}
          </p>
          <Input
            label="RUC"
            value={form.ruc}
            inputMode="numeric"
            maxLength={11}
            onChange={(e) => set("ruc", e.target.value.replace(/\D/g, ""))}
          />
          <Input label="Usuario SOL" value={form.solUser} onChange={(e) => set("solUser", e.target.value)} />
          <Input
            label="Clave SOL"
            type="password"
            value={form.solPassword}
            placeholder={estado.configurado ? "Dejar en blanco para conservar" : ""}
            onChange={(e) => set("solPassword", e.target.value)}
          />
          <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)" }}>
            <label style={labelTextStyle} htmlFor="sunat-cert">
              Certificado .pfx / .p12
            </label>
            <input id="sunat-cert" type="file" accept=".pfx,.p12" onChange={(e) => setCertFile(e.target.files?.[0] ?? null)} />
            <p style={ayudaStyle}>
              {estado.certificado_cargado && !certFile
                ? "Ya hay un certificado cargado. Selecciona uno nuevo solo si quieres reemplazarlo."
                : "Selecciona el certificado del emisor."}
            </p>
          </div>
          <Input
            label="Contraseña del certificado"
            type="password"
            value={form.certPassword}
            placeholder={estado.configurado ? "Dejar en blanco para conservar" : ""}
            onChange={(e) => set("certPassword", e.target.value)}
          />
          <label style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)" }}>
            <span style={labelTextStyle}>Ambiente</span>
            <select value={form.env} onChange={(e) => set("env", e.target.value)} style={selectFieldStyle}>
              <option value="beta">Beta / homologación</option>
              <option value="production">Producción (impacto tributario real)</option>
            </select>
          </label>
          <div style={{ display: "flex", gap: "var(--spacing-12)" }}>
            <Input
              label="Intervalo mínimo (segundos)"
              type="number"
              min={30}
              value={form.minInterval}
              onChange={(e) => set("minInterval", e.target.value)}
            />
            <Input
              label="Máximo de envíos por día"
              type="number"
              min={1}
              value={form.maxEnvios}
              onChange={(e) => set("maxEnvios", e.target.value)}
            />
          </div>
          <label style={{ display: "flex", alignItems: "center", gap: "var(--spacing-8)", fontSize: "var(--text-body)" }}>
            <input type="checkbox" checked={form.activo} onChange={(e) => set("activo", e.target.checked)} />
            Credenciales activas
          </label>
          {form.env === "production" ? (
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
              Producción requiere que el servidor tenga SUNAT_ALLOW_PRODUCTION=true. Cada comprobante aceptado es válido ante SUNAT.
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
            <Button type="submit" disabled={guardando}>
              {guardando ? "Guardando…" : "Guardar credenciales"}
            </Button>
            {estado.configurado ? (
              <Button type="button" variant="ghost" disabled={guardando} onClick={onDelete}>
                Eliminar
              </Button>
            ) : null}
          </div>
        </form>
      </Card>
    </div>
  );
}
