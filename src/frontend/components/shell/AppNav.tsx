"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { ApiError, apiFetch } from "@/lib/api";
import { clearToken, getRol, homePathForRol, setRol } from "@/lib/auth";
import { Button } from "@/components/ui";

type MeResponse = {
  usuario: { email: string; nombre: string; rol: string };
  rol: string;
};

const navLinkBase: React.CSSProperties = {
  fontSize: "var(--text-body)",
  textDecoration: "none",
  padding: "6px 12px",
  borderRadius: "var(--radius-buttons)",
};

export function AppNav() {
  const pathname = usePathname();
  const router = useRouter();
  const [profile, setProfile] = useState<MeResponse | null>(null);
  // El rol se cachea al iniciar sesión: así el menú correcto aparece desde el
  // primer render y no se muestra el de cajero mientras responde /auth/me.
  const [rol, setRolState] = useState<string | null>(() => getRol());

  useEffect(() => {
    let cancelled = false;
    apiFetch<MeResponse>("/api/v1/auth/me")
      .then((data) => {
        if (cancelled) return;
        setProfile(data);
        setRolState(data.rol);
        setRol(data.rol);
      })
      .catch((err) => {
        if (cancelled) return;
        if (err instanceof ApiError && err.status === 401) {
          clearToken();
          router.replace("/login");
          return;
        }
        // Si la API no responde, no degradamos el menú a cajero: mantenemos el
        // rol cacheado y solo perdemos el nombre visible.
        setProfile(null);
      });
    return () => {
      cancelled = true;
    };
  }, [router]);

  async function handleLogout() {
    try {
      await apiFetch("/api/v1/auth/logout", { method: "POST" });
    } catch {
      /* session may already be invalid */
    }
    clearToken();
    router.replace("/login");
  }

  function linkStyle(href: string): React.CSSProperties {
    const active = pathname === href || pathname.startsWith(`${href}/`);
    return {
      ...navLinkBase,
      color: active ? "var(--color-ink-black)" : "var(--color-warm-gray)",
      background: active ? "var(--color-sky-wash)" : "transparent",
      fontWeight: active ? "var(--font-weight-medium)" : "var(--font-weight-regular)",
    };
  }

  const esAdmin = rol === "administrador" || rol === "superadmin";
  const esDesarrollador = rol === "desarrollador" || rol === "superadmin";
  const esSuperadmin = rol === "superadmin";

  return (
    <header
      style={{
        display: "flex",
        alignItems: "center",
        gap: "var(--spacing-16)",
        padding: "var(--spacing-12) var(--spacing-24)",
        background: "var(--color-pure-white)",
        borderBottom: "1px solid var(--color-stone-border)",
      }}
    >
      <Link
        href={homePathForRol(rol ?? undefined)}
        style={{
          fontFamily: "var(--font-family-display)",
          fontSize: "var(--text-subheading)",
          color: "var(--color-ink-black)",
          textDecoration: "none",
          marginRight: "auto",
        }}
      >
        Flow<span className="highlight-span">Facture</span>
      </Link>
      <nav style={{ display: "flex", gap: "var(--spacing-8)", flexWrap: "wrap" }}>
        {rol !== null && rol !== "desarrollador" ? (
          <>
            <Link href="/caja" style={linkStyle("/caja")}>
              Caja
            </Link>
            <Link href="/comprobantes" style={linkStyle("/comprobantes")}>
              Comprobantes
            </Link>
          </>
        ) : null}
        {esDesarrollador ? (
          <Link href="/developers/api-keys" style={linkStyle("/developers")}>
            Desarrollo
          </Link>
        ) : null}
        {esSuperadmin ? (
          <Link href="/plataforma/solicitudes" style={linkStyle("/plataforma")}>
            Plataforma
          </Link>
        ) : null}
        {esAdmin ? (
          <>
            <Link href="/admin/productos" style={linkStyle("/admin/productos")}>
              Productos
            </Link>
            <Link href="/admin/clientes" style={linkStyle("/admin/clientes")}>
              Clientes
            </Link>
            <Link href="/admin/series" style={linkStyle("/admin/series")}>
              Series
            </Link>
            <Link href="/admin/usuarios" style={linkStyle("/admin/usuarios")}>
              Usuarios
            </Link>
            <Link href="/admin/resumenes" style={linkStyle("/admin/resumenes")}>
              Resúmenes
            </Link>
            <Link href="/admin/reportes" style={linkStyle("/admin/reportes")}>
              Reportes
            </Link>
            <Link href="/admin/empresa" style={linkStyle("/admin/empresa")}>
              Empresa
            </Link>
            <Link href="/admin/auditoria" style={linkStyle("/admin/auditoria")}>
              Auditoría
            </Link>
            <Link href="/admin/configuracion" style={linkStyle("/admin/configuracion")}>
              Configuración
            </Link>
          </>
        ) : null}
      </nav>
      {profile ? (
        <Link
          href="/cuenta"
          style={{
            ...linkStyle("/cuenta"),
            maxWidth: "240px",
            overflow: "hidden",
            textOverflow: "ellipsis",
            whiteSpace: "nowrap",
          }}
          title={`Mi cuenta (${profile.usuario.email})`}
        >
          {profile.usuario.nombre || profile.usuario.email}
          {profile.rol ? ` · ${profile.rol}` : ""}
        </Link>
      ) : null}
      <Button variant="ghost" type="button" onClick={() => void handleLogout()}>
        Salir
      </Button>
    </header>
  );
}
