"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";
import { Button } from "@/components/ui";
import { homePathForRol } from "@/lib/auth";
import { ROL_LABEL, type RolUsuario } from "@/lib/usuarios";
import { useAuth } from "./AuthProvider";

type NavItem = { href: string; label: string; exact?: boolean };
type Seccion = { titulo: string; items: NavItem[] };

function seccionesPara(rol: RolUsuario | null): Seccion[] {
  if (rol === null) return [];

  const operacion: Seccion = {
    titulo: "Operación",
    items: [
      { href: "/admin", label: "Dashboard", exact: true },
      { href: "/caja", label: "Caja" },
      { href: "/comprobantes", label: "Comprobantes" },
    ],
  };
  const gestion: Seccion = {
    titulo: "Gestión",
    items: [
      { href: "/admin/productos", label: "Productos" },
      { href: "/admin/clientes", label: "Clientes" },
      { href: "/admin/series", label: "Series" },
      { href: "/admin/usuarios", label: "Usuarios" },
      { href: "/admin/solicitudes", label: "Solicitudes de equipo" },
    ],
  };
  const analisis: Seccion = {
    titulo: "Análisis",
    items: [
      { href: "/admin/resumenes", label: "Resúmenes" },
      { href: "/admin/reportes", label: "Reportes" },
      { href: "/admin/auditoria", label: "Auditoría" },
    ],
  };
  const configuracion: Seccion = {
    titulo: "Configuración",
    items: [
      { href: "/admin/empresa", label: "Empresa" },
      { href: "/admin/configuracion", label: "Configuración" },
      { href: "/developers/docs", label: "Documentación" },
    ],
  };
  const desarrollo: Seccion = {
    titulo: "Desarrollo",
    items: [
      { href: "/developers/docs", label: "Documentación" },
      { href: "/developers/api-keys", label: "API Keys" },
      { href: "/developers/usage", label: "Consumo" },
      { href: "/developers/webhooks", label: "Webhooks" },
    ],
  };

  switch (rol) {
    case "cajero":
      return [{ titulo: "Operación", items: [{ href: "/caja", label: "Caja" }, { href: "/comprobantes", label: "Comprobantes" }] }];
    case "desarrollador":
      return [desarrollo];
    case "administrador":
      return [operacion, gestion, analisis, configuracion];
    case "superadmin":
      return [
        {
          titulo: "Plataforma",
          items: [
            { href: "/plataforma/solicitudes", label: "Solicitudes" },
            { href: "/plataforma/consulta-ruc", label: "Consulta RUC" },
            { href: "/plataforma/empresas", label: "Empresas" },
            { href: "/plataforma/usuarios", label: "Usuarios" },
            { href: "/plataforma/catalogos", label: "Catálogos SUNAT" },
            { href: "/plataforma/parametros", label: "Parámetros" },
            { href: "/plataforma/auditoria", label: "Auditoría" },
          ],
        },
      ];
    default:
      return [];
  }
}

function estaActivo(pathname: string, item: NavItem): boolean {
  if (item.exact) return pathname === item.href;
  return pathname === item.href || pathname.startsWith(`${item.href}/`);
}

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const { me, rol, logout } = useAuth();
  const [menuAbierto, setMenuAbierto] = useState(false);

  useEffect(() => {
    setMenuAbierto(false);
  }, [pathname]);

  const secciones = seccionesPara(rol);
  const contexto =
    rol === "superadmin" ? "Plataforma" : (me?.empresa?.razon_social ?? "");
  const etiquetaRol = rol ? (ROL_LABEL[rol] ?? rol) : "";

  return (
    <>
      <header className="app-topbar">
        <button
          type="button"
          className="app-menu-btn"
          aria-label="Abrir menú"
          aria-expanded={menuAbierto}
          onClick={() => setMenuAbierto((abierto) => !abierto)}
        >
          ☰
        </button>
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
        <div className="app-topbar-context">
          <span style={{ fontSize: "12px", color: "var(--color-warm-gray)" }}>{contexto}</span>
          {rol ? (
            <span style={{ fontSize: "11px", color: "var(--color-ash-gray)", textTransform: "capitalize" }}>
              {etiquetaRol}
            </span>
          ) : null}
        </div>
        {me ? (
          <Link
            href="/cuenta"
            className="app-topbar-profile"
            title={`Mi cuenta (${me.usuario.email})`}
          >
            {me.usuario.nombre || me.usuario.email}
          </Link>
        ) : null}
        <Button variant="ghost" type="button" onClick={() => void logout()}>
          Salir
        </Button>
      </header>

      <div className={`app-overlay ${menuAbierto ? "open" : ""}`} onClick={() => setMenuAbierto(false)} />
      <div className="app-shell">
        <aside className={`app-sidebar ${menuAbierto ? "open" : ""}`}>
          {secciones.map((seccion) => (
            <div key={seccion.titulo} style={{ marginBottom: "var(--spacing-24)" }}>
              <p
                style={{
                  margin: "0 0 var(--spacing-8)",
                  fontSize: "11px",
                  fontWeight: "var(--font-weight-medium)",
                  color: "var(--color-warm-gray)",
                  textTransform: "uppercase",
                  letterSpacing: "0.08em",
                }}
              >
                {seccion.titulo}
              </p>
              <nav style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-4)" }}>
                {seccion.items.map((item) => {
                  const activo = estaActivo(pathname, item);
                  return (
                    <Link
                      key={item.href}
                      href={item.href}
                      style={{
                        padding: "8px 12px",
                        borderRadius: "var(--radius-inputs)",
                        textDecoration: "none",
                        fontSize: "var(--text-body)",
                        color: activo ? "var(--color-ink-black)" : "var(--color-warm-gray)",
                        background: activo ? "var(--color-sky-wash)" : "transparent",
                        fontWeight: activo ? "var(--font-weight-medium)" : "var(--font-weight-regular)",
                      }}
                    >
                      {item.label}
                    </Link>
                  );
                })}
              </nav>
            </div>
          ))}
        </aside>

        <main className="app-main">{children}</main>
      </div>
    </>
  );
}
