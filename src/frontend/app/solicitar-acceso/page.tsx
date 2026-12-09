"use client";

import Link from "next/link";
import { FormEvent, useState } from "react";
import { Button, Card, Input } from "@/components/ui";
import { ApiError, apiFetch } from "@/lib/api";
import { rucValido } from "@/lib/empresa";

const ayuda: React.CSSProperties = { margin: 0, fontSize: "13px", color: "var(--color-warm-gray)" };

export default function SolicitarAccesoPage() {
  const [ruc, setRuc] = useState("");
  const [rucError, setRucError] = useState<string | undefined>();
  const [razonSocial, setRazonSocial] = useState("");
  const [adminNombre, setAdminNombre] = useState("");
  const [adminEmail, setAdminEmail] = useState("");
  const [error, setError] = useState<string | undefined>();
  const [enviando, setEnviando] = useState(false);
  const [enviada, setEnviada] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(undefined);

    const rucLimpio = ruc.replace(/\D/g, "");
    if (!rucValido(rucLimpio)) {
      setRucError("RUC inválido: deben ser 11 dígitos y el dígito verificador debe coincidir.");
      return;
    }
    setRucError(undefined);
    setEnviando(true);
    try {
      await apiFetch("/api/v1/solicitudes-acceso", {
        method: "POST",
        token: null,
        body: {
          ruc: rucLimpio,
          razon_social: razonSocial.trim(),
          admin_nombre: adminNombre.trim(),
          admin_email: adminEmail.trim(),
        },
      });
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
        <p style={{ ...ayuda, marginTop: "var(--spacing-8)", marginBottom: "var(--spacing-24)" }}>
          Emite boletas y facturas a SUNAT con el RUC y las credenciales de tu empresa. Revisaremos la solicitud y
          te entregaremos el acceso del administrador. El responsable técnico crea la API key desde el portal.
        </p>

        {enviada ? (
          <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-16)" }}>
            <p role="status" style={{ margin: 0 }}>
              Solicitud recibida. Revisaremos los datos y te contactaremos al correo indicado.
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
              value={ruc}
              error={rucError}
              onChange={(e) => {
                setRuc(e.target.value.replace(/\D/g, ""));
                setRucError(undefined);
              }}
              required
            />
            <p style={ayuda}>11 dígitos, sin guiones. Ejemplo: 20100070970.</p>
            <Input
              label="Razón social"
              value={razonSocial}
              onChange={(e) => setRazonSocial(e.target.value)}
              required
            />
            <Input
              label="Responsable"
              value={adminNombre}
              onChange={(e) => setAdminNombre(e.target.value)}
              required
            />
            <Input
              label="Correo del responsable"
              type="email"
              value={adminEmail}
              onChange={(e) => setAdminEmail(e.target.value)}
              required
            />
            <p style={ayuda}>
              La cuenta de administrador se crea al aprobar la solicitud; te mostraremos la contraseña temporal una
              sola vez. Después, el administrador crea un usuario desarrollador para generar la API key.
            </p>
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
