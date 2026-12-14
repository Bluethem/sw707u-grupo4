"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { FormEvent, useEffect, useState } from "react";
import { Button, Input } from "@/components/ui";
import { PaginaPublica } from "@/components/shell/PaginaPublica";
import { ApiError, apiFetch } from "@/lib/api";
import { PASSWORD_MIN } from "@/lib/usuarios";

const columna: React.CSSProperties = { display: "flex", flexDirection: "column", gap: "var(--spacing-12)" };

type Estado = "cargando" | "valido" | "invalido" | "listo";

export default function RestablecerPasswordPage() {
  const params = useParams();
  const token = typeof params.token === "string" ? params.token : "";
  const [estado, setEstado] = useState<Estado>("cargando");
  const [email, setEmail] = useState("");
  const [nueva, setNueva] = useState("");
  const [confirmacion, setConfirmacion] = useState("");
  const [mostrar, setMostrar] = useState(false);
  const [enviando, setEnviando] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Solo consulta si el enlace sigue vigente; no lo consume.
  useEffect(() => {
    apiFetch<{ email: string }>(`/api/v1/publico/password/restablecer/${encodeURIComponent(token)}`, { token: null })
      .then((r) => {
        setEmail(r.email);
        setEstado("valido");
      })
      .catch(() => setEstado("invalido"));
  }, [token]);

  const errorNueva = nueva && nueva.length < PASSWORD_MIN ? `Debe tener al menos ${PASSWORD_MIN} caracteres.` : undefined;
  const errorConfirmacion = confirmacion && confirmacion !== nueva ? "No coincide con la nueva contraseña." : undefined;
  const listo = nueva && confirmacion && !errorNueva && !errorConfirmacion;

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (!listo) return;
    setEnviando(true);
    setError(null);
    try {
      await apiFetch("/api/v1/publico/password/restablecer", {
        method: "POST",
        token: null,
        body: { token, password_nueva: nueva },
      });
      setEstado("listo");
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) {
        setEstado("invalido");
      } else {
        setError(err instanceof ApiError ? err.message : "No se pudo cambiar la contraseña.");
      }
    } finally {
      setEnviando(false);
    }
  }

  const tipo = mostrar ? "text" : "password";
  return (
    <PaginaPublica titulo="Nueva" resaltado="contraseña">
      {estado === "cargando" ? (
        <p style={{ margin: 0, color: "var(--color-warm-gray)" }}>Revisando el enlace…</p>
      ) : estado === "invalido" ? (
        <div style={columna}>
          <p role="alert" style={{ margin: 0, color: "var(--color-error-text)" }}>
            El enlace no es válido, ya se usó o venció.
          </p>
          <Link href="/olvide-password" style={{ color: "var(--color-cyan-edge)" }}>
            Pedir un enlace nuevo
          </Link>
        </div>
      ) : estado === "listo" ? (
        <div style={columna}>
          <p role="status" style={{ margin: 0 }}>
            Contraseña actualizada. Cerramos todas tus sesiones abiertas y te enviamos un aviso a tu correo.
          </p>
          <Link href="/login" style={{ color: "var(--color-cyan-edge)" }}>
            Iniciar sesión
          </Link>
        </div>
      ) : (
        <form onSubmit={onSubmit} style={columna}>
          <p style={{ margin: 0 }}>
            Elige una nueva contraseña para <strong>{email}</strong>.
          </p>
          <Input
            label="Nueva contraseña"
            type={tipo}
            autoComplete="new-password"
            value={nueva}
            error={errorNueva}
            onChange={(e) => setNueva(e.target.value)}
          />
          <Input
            label="Repite la nueva contraseña"
            type={tipo}
            autoComplete="new-password"
            value={confirmacion}
            error={errorConfirmacion}
            onChange={(e) => setConfirmacion(e.target.value)}
          />
          <label style={{ display: "flex", alignItems: "center", gap: "var(--spacing-8)", fontSize: "var(--text-body)" }}>
            <input type="checkbox" checked={mostrar} onChange={(e) => setMostrar(e.target.checked)} />
            Mostrar contraseñas
          </label>
          {error ? (
            <p role="alert" style={{ margin: 0, color: "var(--color-error-text)" }}>
              {error}
            </p>
          ) : null}
          <Button type="submit" disabled={!listo || enviando} style={{ width: "100%" }}>
            {enviando ? "Guardando…" : "Guardar contraseña"}
          </Button>
        </form>
      )}
    </PaginaPublica>
  );
}
