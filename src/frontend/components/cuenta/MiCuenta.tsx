"use client";

import { FormEvent, useRef, useState } from "react";
import { Avatar } from "@/components/shell/Avatar";
import { rutasDelMenu } from "@/lib/navegacion";
import { guardarPerfil, reducirImagen, usePerfil, type Preferencias } from "@/lib/perfil";
import { Button, Card, Input } from "@/components/ui";
import { ApiError, apiFetch } from "@/lib/api";
import { PASSWORD_MIN, ROL_LABEL, type UsuarioItem } from "@/lib/usuarios";
import { AuthErrorPanel } from "@/components/shell/AuthErrorPanel";
import { useAuth, type MeResponse } from "@/components/shell/AuthProvider";

const tituloStyle: React.CSSProperties = {
  margin: 0,
  fontSize: "var(--text-subheading)",
  fontFamily: "var(--font-family-display)",
  fontWeight: "var(--font-weight-regular)",
};
const seccionStyle: React.CSSProperties = {
  margin: "0 0 var(--spacing-12)",
  fontSize: "var(--text-body)",
  fontWeight: "var(--font-weight-medium)",
};
const ayudaStyle: React.CSSProperties = { margin: 0, fontSize: "13px", color: "var(--color-warm-gray)" };
const formStyle: React.CSSProperties = { display: "flex", flexDirection: "column", gap: "var(--spacing-12)" };
const datoStyle: React.CSSProperties = { display: "flex", flexDirection: "column", gap: "2px" };
const datoLabelStyle: React.CSSProperties = { fontSize: "13px", color: "var(--color-warm-gray)" };

type Aviso = { tipo: "ok" | "error"; texto: string } | null;

function AvisoLinea({ aviso }: { aviso: Aviso }) {
  if (!aviso) return null;
  return (
    <p
      role={aviso.tipo === "error" ? "alert" : "status"}
      style={{
        margin: 0,
        fontSize: "var(--text-body)",
        color: aviso.tipo === "error" ? "var(--color-error-text)" : "var(--color-ink-black)",
      }}
    >
      {aviso.texto}
    </p>
  );
}

function mensaje(err: unknown): string {
  if (!(err instanceof ApiError)) return "No se pudo completar la operación.";
  // La API antepone la categoría ("datos invalidos: ..."); al usuario le basta el motivo.
  const motivo = err.message.replace(/^datos invalidos:\s*/i, "");
  return motivo.charAt(0).toUpperCase() + motivo.slice(1) + (/[.!?]$/.test(motivo) ? "" : ".");
}

export function MiCuenta() {
  const { me, loading, error, refresh, updateUsuario } = useAuth();

  if (loading) return <p style={ayudaStyle}>Cargando…</p>;
  if (!me) {
    if (error && error.status !== 401) {
      return <AuthErrorPanel error={error} onRetry={() => void refresh()} />;
    }
    return null;
  }

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-16)", maxWidth: "640px" }}>
      <div>
        <h1 style={tituloStyle}>Mi perfil</h1>
        <p style={ayudaStyle}>Tu foto, tus datos, tu contraseña y cómo quieres ver FlowFacture.</p>
      </div>
      <FotoPerfil nombre={me.usuario.nombre || me.usuario.email} />
      <DatosPerfil me={me} onNombre={updateUsuario} />
      <PreferenciasPerfil me={me} />
      <CambiarPassword />
    </div>
  );
}

function DatosPerfil({ me, onNombre }: { me: MeResponse; onNombre: (u: UsuarioItem) => void }) {
  const [nombre, setNombre] = useState(me.usuario.nombre);
  const [aviso, setAviso] = useState<Aviso>(null);
  const [guardando, setGuardando] = useState(false);
  const sinCambios = nombre.trim() === me.usuario.nombre;

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (!nombre.trim()) {
      setAviso({ tipo: "error", texto: "El nombre no puede quedar vacío." });
      return;
    }
    setGuardando(true);
    setAviso(null);
    try {
      const usuario = await apiFetch<UsuarioItem>("/api/v1/auth/me", {
        method: "PATCH",
        body: { nombre },
      });
      onNombre(usuario);
      setNombre(usuario.nombre);
      setAviso({ tipo: "ok", texto: "Nombre actualizado." });
    } catch (err) {
      setAviso({ tipo: "error", texto: mensaje(err) });
    } finally {
      setGuardando(false);
    }
  }

  return (
    <Card>
      <h2 style={seccionStyle}>Tus datos</h2>
      <form onSubmit={onSubmit} style={formStyle}>
        <Input label="Nombre" value={nombre} maxLength={120} onChange={(e) => setNombre(e.target.value)} />
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(160px, 1fr))", gap: "var(--spacing-12)" }}>
          <div style={datoStyle}>
            <span style={datoLabelStyle}>Correo</span>
            <span>{me.usuario.email}</span>
          </div>
          <div style={datoStyle}>
            <span style={datoLabelStyle}>Rol</span>
            <span>{ROL_LABEL[me.rol] ?? me.rol}</span>
          </div>
          {me.empresa ? (
            <div style={datoStyle}>
              <span style={datoLabelStyle}>{me.rol === "desarrollador" ? "Organización" : "Empresa"}</span>
              <span>
                {me.empresa.razon_social}
                {me.rol === "desarrollador" ? "" : ` · RUC ${me.empresa.ruc}`}
              </span>
            </div>
          ) : (
            <div style={datoStyle}>
              <span style={datoLabelStyle}>Cuenta</span>
              <span>Plataforma</span>
            </div>
          )}
        </div>
        <p style={ayudaStyle}>
          {me.rol === "administrador"
            ? "Tu correo se cambia desde Usuarios. Tu propio rol no lo puedes cambiar: debe hacerlo otro administrador."
            : me.rol === "desarrollador"
              ? "Tu usuario pertenece a esta organización. Las API keys emiten con el RUC y las credenciales SUNAT de la empresa, no con datos personales."
              : me.rol === "superadmin"
                ? "Cuenta de plataforma: no pertenece a una empresa. Administra tenants, usuarios y solicitudes desde el menú Plataforma."
                : "El correo y el rol solo los puede cambiar un administrador."}
        </p>
        <AvisoLinea aviso={aviso} />
        <div>
          <Button type="submit" disabled={guardando || sinCambios}>
            {guardando ? "Guardando…" : "Guardar nombre"}
          </Button>
        </div>
      </form>
    </Card>
  );
}

type Verificacion = { verificacion_id: string; email: string; expira_en: string };

function CambiarPassword() {
  const [actual, setActual] = useState("");
  const [nueva, setNueva] = useState("");
  const [confirmacion, setConfirmacion] = useState("");
  const [mostrar, setMostrar] = useState(false);
  const [aviso, setAviso] = useState<Aviso>(null);
  const [guardando, setGuardando] = useState(false);
  const [verificacion, setVerificacion] = useState<Verificacion | null>(null);
  const [codigo, setCodigo] = useState("");

  const errorNueva =
    nueva && nueva.length < PASSWORD_MIN
      ? `Debe tener al menos ${PASSWORD_MIN} caracteres.`
      : nueva && nueva === actual
        ? "Debe ser distinta de la actual."
        : undefined;
  const errorConfirmacion = confirmacion && confirmacion !== nueva ? "No coincide con la nueva contraseña." : undefined;
  const listo = actual && nueva && confirmacion && !errorNueva && !errorConfirmacion;

  /** Paso 1: valida la contraseña actual y la nueva y envía el código al correo. */
  async function pedirCodigo() {
    setGuardando(true);
    setAviso(null);
    try {
      const v = await apiFetch<Verificacion>("/api/v1/auth/password", {
        method: "POST",
        body: { password_actual: actual, password_nueva: nueva },
      });
      setVerificacion(v);
      setCodigo("");
      setAviso({ tipo: "ok", texto: `Te enviamos un código de 6 dígitos a ${v.email}. Vence en 15 minutos.` });
    } catch (err) {
      setAviso({ tipo: "error", texto: mensaje(err) });
    } finally {
      setGuardando(false);
    }
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (!listo) return;
    await pedirCodigo();
  }

  /** Paso 2: confirma el código; recién aquí cambia la contraseña. */
  async function confirmar(e: FormEvent) {
    e.preventDefault();
    if (!verificacion || codigo.length !== 6) return;
    setGuardando(true);
    setAviso(null);
    try {
      const res = await apiFetch<{ sesiones_cerradas: number }>("/api/v1/auth/password/confirmar", {
        method: "POST",
        body: { verificacion_id: verificacion.verificacion_id, codigo },
      });
      setActual("");
      setNueva("");
      setConfirmacion("");
      setCodigo("");
      setVerificacion(null);
      const n = res.sesiones_cerradas;
      setAviso({
        tipo: "ok",
        texto:
          (n > 0
            ? `Contraseña actualizada. Se cerró la sesión en ${n} ${n === 1 ? "otro equipo" : "otros equipos"}.`
            : "Contraseña actualizada.") + " Te enviamos un aviso a tu correo.",
      });
    } catch (err) {
      setAviso({ tipo: "error", texto: mensaje(err) });
    } finally {
      setGuardando(false);
    }
  }

  function cancelar() {
    setVerificacion(null);
    setCodigo("");
    setAviso(null);
  }

  const tipo = mostrar ? "text" : "password";
  return (
    <Card>
      <h2 style={seccionStyle}>Cambiar contraseña</h2>
      {verificacion ? (
        <form onSubmit={confirmar} style={formStyle}>
          <p style={{ margin: 0, fontSize: "var(--text-body)" }}>
            Para confirmar que eres tú, escribe el código que enviamos a <strong>{verificacion.email}</strong>.
          </p>
          <Input
            label="Código de verificación"
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={6}
            value={codigo}
            onChange={(e) => setCodigo(e.target.value.replace(/\D/g, "").slice(0, 6))}
          />
          <p style={ayudaStyle}>
            ¿No llegó? Revisa la carpeta de spam o pide otro código; el anterior deja de valer.
          </p>
          <AvisoLinea aviso={aviso} />
          <div style={{ display: "flex", flexWrap: "wrap", gap: "var(--spacing-8)" }}>
            <Button type="submit" disabled={codigo.length !== 6 || guardando}>
              {guardando ? "Confirmando…" : "Confirmar cambio"}
            </Button>
            <Button type="button" variant="ghost" disabled={guardando} onClick={() => void pedirCodigo()}>
              Enviar otro código
            </Button>
            <Button type="button" variant="ghost" disabled={guardando} onClick={cancelar}>
              Cancelar
            </Button>
          </div>
        </form>
      ) : (
        <form onSubmit={onSubmit} style={formStyle}>
          <Input
            label="Contraseña actual"
            type={tipo}
            autoComplete="current-password"
            value={actual}
            onChange={(e) => setActual(e.target.value)}
          />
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
          <p style={ayudaStyle}>
            Te enviaremos un código a tu correo para confirmar el cambio. Al cambiarla se cierran tus sesiones abiertas
            en otros equipos; esta sigue activa.
          </p>
          <AvisoLinea aviso={aviso} />
          <div>
            <Button type="submit" disabled={!listo || guardando}>
              {guardando ? "Enviando código…" : "Continuar"}
            </Button>
          </div>
        </form>
      )}
    </Card>
  );
}

function FotoPerfil({ nombre }: { nombre: string }) {
  const perfil = usePerfil();
  const input = useRef<HTMLInputElement>(null);
  const [aviso, setAviso] = useState<Aviso>(null);
  const [guardando, setGuardando] = useState(false);

  async function elegir(archivo: File | undefined) {
    if (!archivo) return;
    setAviso(null);
    setGuardando(true);
    try {
      const reducida = await reducirImagen(archivo);
      await guardarPerfil({ avatar: reducida });
      setAviso({ tipo: "ok", texto: "Foto actualizada." });
    } catch (err) {
      setAviso({ tipo: "error", texto: err instanceof ApiError ? mensaje(err) : (err as Error).message });
    } finally {
      setGuardando(false);
      if (input.current) input.current.value = "";
    }
  }

  async function quitar() {
    setAviso(null);
    setGuardando(true);
    try {
      await guardarPerfil({ avatar: "" });
      setAviso({ tipo: "ok", texto: "Foto quitada." });
    } catch (err) {
      setAviso({ tipo: "error", texto: mensaje(err) });
    } finally {
      setGuardando(false);
    }
  }

  return (
    <Card style={{ padding: "var(--spacing-16)", boxShadow: "none" }}>
      <h2 style={seccionStyle}>Foto</h2>
      <div style={{ display: "flex", alignItems: "center", gap: "var(--spacing-16)", flexWrap: "wrap" }}>
        <Avatar src={perfil?.avatar} nombre={nombre} size={72} />
        <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
          <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
            <Button type="button" disabled={guardando} onClick={() => input.current?.click()}>
              {perfil?.avatar ? "Cambiar foto" : "Subir foto"}
            </Button>
            {perfil?.avatar ? (
              <Button type="button" variant="ghost" disabled={guardando} onClick={() => void quitar()}>
                Quitar
              </Button>
            ) : null}
          </div>
          <p style={ayudaStyle}>PNG, JPEG o WebP. Se recorta al centro y se reduce a 160 × 160 px.</p>
          <input
            ref={input}
            type="file"
            accept="image/png,image/jpeg,image/webp"
            hidden
            onChange={(e) => void elegir(e.target.files?.[0])}
          />
        </div>
      </div>
      <div style={{ marginTop: aviso ? "var(--spacing-12)" : 0 }}>
        <AvisoLinea aviso={aviso} />
      </div>
    </Card>
  );
}

function PreferenciasPerfil({ me }: { me: MeResponse }) {
  const perfil = usePerfil();
  const [aviso, setAviso] = useState<Aviso>(null);
  const prefs: Preferencias = perfil?.preferencias ?? {};
  const rutas = rutasDelMenu(me.rol);

  async function cambiar(cambio: Preferencias, texto: string) {
    setAviso(null);
    try {
      await guardarPerfil({ preferencias: cambio });
      setAviso({ tipo: "ok", texto });
    } catch (err) {
      setAviso({ tipo: "error", texto: mensaje(err) });
    }
  }

  const selectStyle: React.CSSProperties = {
    padding: "8px 10px",
    border: "1px solid var(--color-stone-border)",
    borderRadius: "var(--radius-inputs)",
    font: "inherit",
    background: "var(--color-pure-white)",
  };

  return (
    <Card style={{ padding: "var(--spacing-16)", boxShadow: "none" }}>
      <h2 style={seccionStyle}>Preferencias</h2>
      <div style={formStyle}>
        <label style={datoStyle}>
          <span style={datoLabelStyle}>Página al iniciar sesión</span>
          <select
            value={prefs.pagina_inicio ?? ""}
            disabled={!perfil}
            style={selectStyle}
            onChange={(e) => void cambiar({ pagina_inicio: e.target.value }, "Página de inicio guardada.")}
          >
            <option value="">La de siempre según tu rol</option>
            {rutas.map((r) => (
              <option key={r.href} value={r.href}>
                {r.label}
              </option>
            ))}
          </select>
        </label>
        <label style={{ display: "flex", gap: 8, alignItems: "flex-start", fontSize: "var(--text-body)" }}>
          <input
            type="checkbox"
            checked={prefs.menu_solo_actual === true}
            disabled={!perfil}
            onChange={(e) =>
              void cambiar(
                { menu_solo_actual: e.target.checked },
                e.target.checked ? "El menú mostrará abierta solo la sección actual." : "El menú recordará las secciones que abras.",
              )
            }
          />
          <span>
            Menú compacto: abrir solo la sección de la página en la que estoy
            <span style={{ display: "block", ...ayudaStyle }}>
              Si lo desactivas, el menú recuerda qué secciones dejaste abiertas o cerradas, también en otros equipos.
            </span>
          </span>
        </label>
        {(prefs.menu_cerrado?.length ?? 0) > 0 ? (
          <div>
            <Button
              type="button"
              variant="ghost"
              onClick={() => {
                window.localStorage.removeItem("ff.menu_cerrado");
                void cambiar({ menu_cerrado: [] }, "Todas las secciones del menú quedaron abiertas.");
              }}
            >
              Abrir todas las secciones del menú
            </Button>
          </div>
        ) : null}
        <AvisoLinea aviso={aviso} />
      </div>
    </Card>
  );
}
