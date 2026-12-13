"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useState } from "react";
import { Button, Card } from "@/components/ui";
import { ApiError, apiFetch } from "@/lib/api";

const ayuda: React.CSSProperties = { margin: 0, fontSize: "13px", color: "var(--color-warm-gray)" };

type Estado = "inicial" | "enviando" | "listo" | "error";

// La confirmación espera un clic: algunos clientes de correo abren los enlaces
// para revisarlos, y una confirmación automática al cargar la página los
// contaría como si la persona hubiera hecho clic.
export default function VerificarCorreoPage() {
  const params = useParams();
  const token = typeof params.token === "string" ? params.token : "";
  const [estado, setEstado] = useState<Estado>("inicial");
  const [mensaje, setMensaje] = useState<string | undefined>();

  async function confirmar() {
    setEstado("enviando");
    try {
      const res = await apiFetch<{ mensaje?: string; razon_social?: string }>("/api/v1/solicitudes-acceso/verificar", {
        method: "POST",
        token: null,
        body: { token },
      });
      setMensaje(res?.mensaje);
      setEstado("listo");
    } catch (err) {
      setMensaje(err instanceof ApiError ? err.message : "No se pudo confirmar el correo.");
      setEstado("error");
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
      <Card style={{ width: "100%", maxWidth: 480 }}>
        <p style={{ ...ayuda, textTransform: "uppercase", letterSpacing: "0.08em" }}>FlowFacture</p>
        <h1
          style={{
            margin: "var(--spacing-4) 0 var(--spacing-8)",
            fontSize: "var(--text-heading-sm)",
            lineHeight: "var(--leading-heading-sm)",
            fontFamily: "var(--font-family-display)",
            fontWeight: "var(--font-weight-regular)",
          }}
        >
          Confirma tu <span className="highlight-span">correo</span>
        </h1>

        {estado === "listo" ? (
          <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-12)" }}>
            <p role="status" style={{ margin: 0 }}>
              {mensaje ?? "Correo confirmado. Revisaremos la solicitud y te avisaremos."}
            </p>
            <Link href="/login" style={{ color: "var(--color-cyan-edge)" }}>
              Ir al inicio de sesión
            </Link>
          </div>
        ) : (
          <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-12)" }}>
            <p style={{ margin: 0 }}>
              Confirma que este correo es tuyo para que revisemos la solicitud de alta de tu empresa.
            </p>
            {estado === "error" ? (
              <p role="alert" style={{ margin: 0, color: "var(--color-error-text)" }}>
                {mensaje} Si el enlace venció, envía la solicitud de nuevo desde{" "}
                <Link href="/solicitar-acceso" style={{ color: "var(--color-cyan-edge)" }}>
                  solicitar acceso
                </Link>
                .
              </p>
            ) : null}
            <Button type="button" onClick={() => void confirmar()} disabled={estado === "enviando" || !token}>
              {estado === "enviando" ? "Confirmando…" : "Confirmar mi correo"}
            </Button>
          </div>
        )}
      </Card>
    </main>
  );
}
