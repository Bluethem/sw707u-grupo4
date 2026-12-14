"use client";

import { useRef, useState } from "react";
import { Button, Card } from "@/components/ui";
import { useAuth } from "@/components/shell/AuthProvider";
import { guardarLogoEmpresa, reducirLogo, useLogoEmpresa } from "@/lib/logo";

// Logo de la empresa: lo sube el administrador y lo ven todos sus usuarios
// (administrador y cajeros) en la barra superior.
export function EmpresaLogoForm() {
  const { me } = useAuth();
  const logo = useLogoEmpresa(me?.empresa?.ruc);
  const input = useRef<HTMLInputElement>(null);
  const [ocupado, setOcupado] = useState(false);
  const [error, setError] = useState<string | undefined>();
  const [aviso, setAviso] = useState<string | undefined>();

  async function guardar(valor: string | null, mensaje: string) {
    setOcupado(true);
    setError(undefined);
    setAviso(undefined);
    try {
      await guardarLogoEmpresa(valor);
      setAviso(mensaje);
    } catch (e) {
      setError(e instanceof Error ? e.message : "No se pudo guardar el logo");
    } finally {
      setOcupado(false);
    }
  }

  async function elegir(archivo: File | undefined) {
    if (!archivo) return;
    try {
      const datos = await reducirLogo(archivo);
      await guardar(datos, "Logo actualizado. Ya lo ven tus cajeros.");
    } catch (e) {
      setError(e instanceof Error ? e.message : "No se pudo leer la imagen");
    } finally {
      if (input.current) input.current.value = "";
    }
  }

  return (
    <Card style={{ maxWidth: "720px" }}>
      <h2 style={{ margin: "0 0 var(--spacing-4)", fontSize: "var(--text-body-large, 16px)", fontWeight: "var(--font-weight-medium)" }}>
        Logo de la empresa
      </h2>
      <p style={{ margin: "0 0 var(--spacing-12)", color: "var(--color-warm-gray)", fontSize: "13px" }}>
        Se muestra en la barra superior de tu equipo (administrador y cajeros). PNG, JPEG o WebP;
        se reduce a 320 px de lado.
      </p>
      <div style={{ display: "flex", gap: "var(--spacing-16)", alignItems: "center", flexWrap: "wrap" }}>
        <div style={{
          width: 160, height: 80, border: "1px dashed var(--color-stone-border)", borderRadius: "var(--radius-inputs)",
          display: "flex", alignItems: "center", justifyContent: "center", background: "var(--color-pure-white)",
        }}>
          {logo ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={logo} alt="Logo de la empresa" style={{ maxWidth: 150, maxHeight: 70, objectFit: "contain" }} />
          ) : (
            <span style={{ fontSize: "12px", color: "var(--color-ash-gray)" }}>Sin logo</span>
          )}
        </div>
        <div style={{ display: "flex", gap: "var(--spacing-8)" }}>
          <input
            ref={input}
            type="file"
            accept="image/png,image/jpeg,image/webp"
            hidden
            onChange={(ev) => void elegir(ev.target.files?.[0])}
          />
          <Button type="button" disabled={ocupado} onClick={() => input.current?.click()}>
            {logo ? "Cambiar logo" : "Subir logo"}
          </Button>
          {logo ? (
            <Button type="button" variant="ghost" disabled={ocupado} onClick={() => void guardar(null, "Logo quitado.")}>
              Quitar
            </Button>
          ) : null}
        </div>
      </div>
      {error && <p role="alert" style={{ margin: "var(--spacing-8) 0 0", color: "var(--color-error-text)", fontSize: "13px" }}>{error}</p>}
      {aviso && <p role="status" style={{ margin: "var(--spacing-8) 0 0", color: "var(--color-success-text, #2f7a3d)", fontSize: "13px" }}>{aviso}</p>}
    </Card>
  );
}
