"use client";

import { useRouter } from "next/navigation";
import Link from "next/link";
import { FormEvent, useEffect, useRef, useState } from "react";
import { Button, Card, Input } from "@/components/ui";
import { ApiError, apiFetch } from "@/lib/api";
import { setToken } from "@/lib/auth";
import { destinoInicial, olvidarPerfil } from "@/lib/perfil";
import { useAuth } from "@/components/shell/AuthProvider";

export default function LoginPage() {
  const router = useRouter();
  const { me, loading: authLoading, refresh } = useAuth();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [formError, setFormError] = useState<string | undefined>();
  const [submitting, setSubmitting] = useState(false);
  const entrando = useRef(false);

  useEffect(() => {
    if (!authLoading && me && !entrando.current) {
      void destinoInicial(me.rol).then((ruta) => router.replace(ruta));
    }
  }, [authLoading, me, router]);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setFormError(undefined);
    setSubmitting(true);
    entrando.current = true;
    try {
      const data = await apiFetch<{ token: string }>("/api/v1/auth/login", {
        method: "POST",
        body: { email, password },
        token: null,
      });
      setToken(data.token);
      olvidarPerfil();
      const next = await refresh();
      if (!next) {
        setFormError("No se pudo cargar tu perfil. Reintenta en unos segundos.");
        entrando.current = false;
        return;
      }
      router.replace(await destinoInicial(next.rol));
    } catch (err) {
      entrando.current = false;
      if (err instanceof ApiError && err.status === 401) {
        setFormError("Credenciales inválidas");
      } else if (err instanceof ApiError) {
        setFormError(err.message);
      } else {
        setFormError("No se pudo iniciar sesión");
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <main className="auth-main">
      <Card style={{ width: "100%", maxWidth: "400px" }}>
        <h1
          style={{
            fontSize: "var(--text-heading-sm)",
            lineHeight: "var(--leading-heading-sm)",
            letterSpacing: "var(--tracking-heading-sm)",
            marginBottom: "var(--spacing-8)",
            textAlign: "center",
          }}
        >
          Inicia en tu caja <span className="highlight-span">rápida</span>
        </h1>
        <p
          style={{
            textAlign: "center",
            marginBottom: "var(--spacing-24)",
            fontSize: "var(--text-body)",
          }}
        >
          FlowFacture — punto de venta
        </p>
        <form
          onSubmit={(e) => void onSubmit(e)}
          style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-16)" }}
        >
          <Input
            label="Correo"
            type="email"
            name="email"
            autoComplete="username"
            value={email}
            onChange={(ev) => setEmail(ev.target.value)}
            required
          />
          <Input
            label="Contraseña"
            type="password"
            name="password"
            autoComplete="current-password"
            value={password}
            onChange={(ev) => setPassword(ev.target.value)}
            required
          />
          {formError ? (
            <p style={{ margin: 0, fontSize: "var(--text-body)", color: "var(--color-error-text)" }}>
              {formError}
            </p>
          ) : null}
          <Button type="submit" disabled={submitting} style={{ width: "100%" }}>
            {submitting ? "Ingresando…" : "Iniciar sesión"}
          </Button>
        </form>
        <p style={{ textAlign: "center", margin: "var(--spacing-12) 0 0", fontSize: "13px" }}>
          <Link href="/olvide-password" style={{ color: "var(--color-cyan-edge)" }}>
            ¿Olvidaste tu contraseña?
          </Link>
        </p>
        <p style={{ textAlign: "center", margin: "var(--spacing-16) 0 0", fontSize: "13px", color: "var(--color-warm-gray)" }}>
          ¿Tu empresa aún no tiene cuenta?{" "}
          <Link href="/solicitar-acceso" style={{ color: "var(--color-cyan-edge)" }}>
            Solicita acceso
          </Link>
        </p>
      </Card>
    </main>
  );
}
