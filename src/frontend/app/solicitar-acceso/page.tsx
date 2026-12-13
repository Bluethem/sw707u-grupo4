"use client";

import Link from "next/link";
import { FormEvent, useState } from "react";
import { Button, Card, Input } from "@/components/ui";
import { ApiError, apiFetch } from "@/lib/api";
import { rucValido } from "@/lib/empresa";

type Modo = "empresa" | "desarrollador";

const ayuda: React.CSSProperties = { margin: 0, fontSize: "13px", color: "var(--color-warm-gray)" };

const tabBase: React.CSSProperties = {
  flex: 1,
  padding: "8px 12px",
  borderRadius: "var(--radius-buttons)",
  border: "1px solid var(--color-stone-border)",
  background: "var(--color-pure-white)",
  color: "var(--color-warm-gray)",
  cursor: "pointer",
  fontSize: "var(--text-body)",
};

export default function SolicitarAccesoPage() {
  const [modo, setModo] = useState<Modo>("empresa");

  const [empresaRuc, setEmpresaRuc] = useState("");
  const [empresaRazon, setEmpresaRazon] = useState("");
  const [empresaAdmin, setEmpresaAdmin] = useState("");
  const [empresaEmail, setEmpresaEmail] = useState("");
  const [aceptaPrivacidad, setAceptaPrivacidad] = useState(false);
  const [mensaje, setMensaje] = useState<string | undefined>();

  const [devRuc, setDevRuc] = useState("");
  const [devNombre, setDevNombre] = useState("");
  const [devEmail, setDevEmail] = useState("");

  const [rucError, setRucError] = useState<string | undefined>();
  const [error, setError] = useState<string | undefined>();
  const [enviando, setEnviando] = useState(false);
  const [enviada, setEnviada] = useState(false);

  function cambiarModo(nuevo: Modo) {
    setModo(nuevo);
    setError(undefined);
    setRucError(undefined);
    setEnviada(false);
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(undefined);
    const ruc = (modo === "empresa" ? empresaRuc : devRuc).replace(/\D/g, "");
    if (!rucValido(ruc)) {
      setRucError("RUC inválido: deben ser 11 dígitos y el dígito verificador debe coincidir.");
      return;
    }
    setRucError(undefined);
    if (modo === "empresa" && !aceptaPrivacidad) {
      setError("Para continuar debes aceptar la política de privacidad.");
      return;
    }
    setEnviando(true);
    try {
      if (modo === "empresa") {
        const res = await apiFetch<{ mensaje?: string }>("/api/v1/solicitudes-acceso", {
          method: "POST",
          token: null,
          body: {
            ruc,
            razon_social: empresaRazon.trim(),
            admin_nombre: empresaAdmin.trim(),
            admin_email: empresaEmail.trim(),
            acepta_privacidad: aceptaPrivacidad,
          },
        });
        setMensaje(res?.mensaje);
      } else {
        await apiFetch("/api/v1/solicitudes-desarrollador", {
          method: "POST",
          token: null,
          body: { ruc, nombre: devNombre.trim(), email: devEmail.trim() },
        });
      }
      setEnviada(true);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "No se pudo enviar la solicitud");
    } finally {
      setEnviando(false);
    }
  }

  return (
    <main
      style={{
        minHeight: "100vh",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        padding: "var(--spacing-24)",
      }}
    >
      <Card style={{ width: "100%", maxWidth: 560 }}>
        <p style={{ margin: "0 0 var(--spacing-4)", fontSize: "12px", letterSpacing: "0.08em", textTransform: "uppercase", color: "var(--color-warm-gray)" }}>
          FlowFacture para empresas
        </p>
        <h1
          style={{
            margin: 0,
            fontSize: "var(--text-heading-sm)",
            lineHeight: "var(--leading-heading-sm)",
            letterSpacing: "var(--tracking-heading-sm)",
            fontFamily: "var(--font-family-display)",
            fontWeight: "var(--font-weight-regular)",
          }}
        >
          Solicita acceso a la <span className="highlight-span">API</span>
        </h1>

        <div style={{ display: "flex", gap: "var(--spacing-8)", margin: "var(--spacing-16) 0" }}>
          <button
            type="button"
            onClick={() => cambiarModo("empresa")}
            style={
              modo === "empresa"
                ? { ...tabBase, background: "var(--color-sky-wash)", color: "var(--color-ink-black)", fontWeight: "var(--font-weight-medium)" }
                : tabBase
            }
          >
            Registrar mi empresa
          </button>
          <button
            type="button"
            onClick={() => cambiarModo("desarrollador")}
            style={
              modo === "desarrollador"
                ? { ...tabBase, background: "var(--color-sky-wash)", color: "var(--color-ink-black)", fontWeight: "var(--font-weight-medium)" }
                : tabBase
            }
          >
            Soy desarrollador
          </button>
        </div>

        <p style={{ ...ayuda, marginBottom: "var(--spacing-24)" }}>
          {modo === "empresa"
            ? "Emite boletas y facturas a SUNAT con el RUC y las credenciales de tu empresa. Revisaremos la solicitud y te entregaremos el acceso del administrador."
            : "Si quieres administrar las API keys de una empresa que ya usa FlowFacture, envía la solicitud y su administrador la aprobará."}
        </p>

        {enviada ? (
          <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-16)" }}>
            <p role="status" style={{ margin: 0 }}>
              {modo === "empresa"
                ? mensaje ??
                  "Te enviamos un correo para confirmar tu dirección. Revisaremos la solicitud cuando lo confirmes."
                : "Solicitud enviada. El administrador de la empresa revisará tu acceso."}
            </p>
            <Link href="/login" style={{ color: "var(--color-cyan-edge)", fontSize: "var(--text-body)" }}>
              Volver al inicio de sesión
            </Link>
          </div>
        ) : (
          <form onSubmit={(e) => void onSubmit(e)} style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-12)" }}>
            <Input
              label="RUC de la empresa"
              inputMode="numeric"
              maxLength={11}
              value={modo === "empresa" ? empresaRuc : devRuc}
              error={rucError}
              onChange={(e) => {
                const value = e.target.value.replace(/\D/g, "");
                if (modo === "empresa") setEmpresaRuc(value);
                else setDevRuc(value);
                setRucError(undefined);
              }}
              required
            />
            <p style={ayuda}>11 dígitos, sin guiones. Ejemplo: 20100070970.</p>

            {modo === "empresa" ? (
              <>
                <Input label="Razón social" value={empresaRazon} onChange={(e) => setEmpresaRazon(e.target.value)} required />
                <Input label="Responsable" value={empresaAdmin} onChange={(e) => setEmpresaAdmin(e.target.value)} required />
                <Input
                  label="Correo del responsable"
                  type="email"
                  value={empresaEmail}
                  onChange={(e) => setEmpresaEmail(e.target.value)}
                  required
                />
                <p style={ayuda}>
                  Verificamos el RUC con el padrón de SUNAT (debe estar activo y habido) y te enviaremos un correo para
                  confirmar tu dirección. La cuenta de administrador se crea al aprobar la solicitud.
                </p>
                <label style={{ display: "flex", gap: "var(--spacing-8)", alignItems: "flex-start", fontSize: "13px" }}>
                  <input
                    type="checkbox"
                    checked={aceptaPrivacidad}
                    onChange={(e) => setAceptaPrivacidad(e.target.checked)}
                    style={{ marginTop: 3 }}
                  />
                  <span>
                    Autorizo el tratamiento de mis datos personales para gestionar esta solicitud y el servicio, según la{" "}
                    <Link href="/privacidad" target="_blank" style={{ color: "var(--color-cyan-edge)" }}>
                      política de privacidad
                    </Link>{" "}
                    (Ley N.° 29733).
                  </span>
                </label>
              </>
            ) : (
              <>
                <Input label="Nombre del desarrollador" value={devNombre} onChange={(e) => setDevNombre(e.target.value)} required />
                <Input
                  label="Correo del desarrollador"
                  type="email"
                  value={devEmail}
                  onChange={(e) => setDevEmail(e.target.value)}
                  required
                />
                <p style={ayuda}>
                  El administrador de la empresa recibe la solicitud y decide si te da acceso como desarrollador.
                </p>
              </>
            )}

            {error ? (
              <p role="alert" style={{ margin: 0, color: "var(--color-error-text)" }}>
                {error}
              </p>
            ) : null}
            <div style={{ display: "flex", justifyContent: "space-between", gap: "var(--spacing-8)", flexWrap: "wrap" }}>
              <Link href="/login" style={{ alignSelf: "center", color: "var(--color-warm-gray)", fontSize: "var(--text-body)" }}>
                Ya tengo cuenta
              </Link>
              <Button type="submit" disabled={enviando}>
                {enviando ? "Enviando…" : "Enviar solicitud"}
              </Button>
            </div>
          </form>
        )}
      </Card>
    </main>
  );
}
