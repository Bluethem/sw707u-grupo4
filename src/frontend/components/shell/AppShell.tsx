"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useMemo, useState, type ReactNode } from "react";
import { Button } from "@/components/ui";
import { homePathForRol } from "@/lib/auth";
import { seccionesPara, type NavItem, type Seccion } from "@/lib/navegacion";
import { useLogoEmpresa } from "@/lib/logo";
import { guardarPerfil, usePerfil } from "@/lib/perfil";
import { ROL_LABEL } from "@/lib/usuarios";
import { useAuth } from "./AuthProvider";
import { Avatar } from "./Avatar";

function estaActivo(pathname: string, item: NavItem): boolean {
  if (item.exact) return pathname === item.href;
  return pathname === item.href || pathname.startsWith(`${item.href}/`);
}

const CLAVE_MENU = "ff.menu_cerrado";

function leerCerradas(): string[] {
  if (typeof window === "undefined") return [];
  try {
    const v = JSON.parse(window.localStorage.getItem(CLAVE_MENU) ?? "[]");
    return Array.isArray(v) ? v.filter((x) => typeof x === "string") : [];
  } catch {
    return [];
  }
}

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const { me, rol, logout } = useAuth();
  const perfil = usePerfil();
  const [menuAbierto, setMenuAbierto] = useState(false);
  const [cerradas, setCerradas] = useState<string[]>(leerCerradas);
  // En el menú compacto, secciones abiertas a mano hasta cambiar de página.
  const [abiertasAhora, setAbiertasAhora] = useState<string[]>([]);

  useEffect(() => {
    setMenuAbierto(false);
    setAbiertasAhora([]);
  }, [pathname]);

  // Las preferencias guardadas en el perfil mandan sobre la copia local.
  useEffect(() => {
    const guardadas = perfil?.preferencias.menu_cerrado;
    if (Array.isArray(guardadas)) {
      setCerradas(guardadas);
      window.localStorage.setItem(CLAVE_MENU, JSON.stringify(guardadas));
    }
  }, [perfil?.preferencias.menu_cerrado]);

  const secciones = seccionesPara(rol);
  const seccionActual = useMemo(
    () => secciones.find((sec) => sec.items.some((item) => estaActivo(pathname, item)))?.titulo,
    [secciones, pathname],
  );
  const soloActual = perfil?.preferencias.menu_solo_actual === true;

  function estaAbierta(seccion: Seccion): boolean {
    if (soloActual) return seccion.titulo === seccionActual || abiertasAhora.includes(seccion.titulo);
    if (seccion.titulo === seccionActual && !cerradas.includes(seccion.titulo)) return true;
    return !cerradas.includes(seccion.titulo);
  }

  function alternar(seccion: Seccion) {
    const abierta = estaAbierta(seccion);
    if (soloActual) {
      setAbiertasAhora((prev) =>
        abierta ? prev.filter((t) => t !== seccion.titulo) : [...prev, seccion.titulo],
      );
      return;
    }
    const siguiente = abierta
      ? Array.from(new Set([...cerradas, seccion.titulo]))
      : cerradas.filter((t) => t !== seccion.titulo);
    setCerradas(siguiente);
    window.localStorage.setItem(CLAVE_MENU, JSON.stringify(siguiente));
    void guardarPerfil({ preferencias: { menu_cerrado: siguiente } }).catch(() => undefined);
  }

  const contexto =
    rol === "superadmin" ? "Plataforma" : (me?.empresa?.razon_social ?? "");
  const logoEmpresa = useLogoEmpresa(rol && rol !== "superadmin" ? me?.empresa?.ruc : undefined);
  const etiquetaRol = rol ? (ROL_LABEL[rol] ?? rol) : "";
  const nombre = me?.usuario.nombre || me?.usuario.email || "";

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
        {logoEmpresa ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={logoEmpresa}
            alt={`Logo de ${contexto}`}
            style={{ maxHeight: 32, maxWidth: 110, objectFit: "contain" }}
          />
        ) : null}
        <div className="app-topbar-context">
          <span style={{ fontSize: "12px", color: "var(--color-warm-gray)" }}>{contexto}</span>
          {rol ? (
            <span style={{ fontSize: "11px", color: "var(--color-ash-gray)", textTransform: "capitalize" }}>
              {etiquetaRol}
            </span>
          ) : null}
        </div>
        {me ? (
          <Link href="/cuenta" className="app-topbar-profile" title={`Mi perfil (${me.usuario.email})`}>
            <Avatar src={perfil?.avatar} nombre={nombre} size={30} />
            <span className="app-topbar-profile-nombre">{nombre}</span>
          </Link>
        ) : null}
        <Button variant="ghost" type="button" onClick={() => void logout()}>
          Salir
        </Button>
      </header>

      <div className={`app-overlay ${menuAbierto ? "open" : ""}`} onClick={() => setMenuAbierto(false)} />
      <div className="app-shell">
        <aside className={`app-sidebar ${menuAbierto ? "open" : ""}`} aria-label="Menú principal">
          {secciones.map((seccion) => {
            const abierta = estaAbierta(seccion);
            const idLista = `menu-${seccion.titulo.normalize("NFD").replace(/[^a-zA-Z]/g, "").toLowerCase()}`;
            return (
              <div key={seccion.titulo} className="app-nav-seccion">
                <button
                  type="button"
                  className="app-nav-titulo"
                  aria-expanded={abierta}
                  aria-controls={idLista}
                  onClick={() => alternar(seccion)}
                >
                  <span>{seccion.titulo}</span>
                  <span className={`app-nav-chevron ${abierta ? "abierta" : ""}`} aria-hidden>
                    ▸
                  </span>
                </button>
                {abierta ? (
                  <nav id={idLista} className="app-nav-lista">
                    {seccion.items.map((item: NavItem) => {
                      const activo = estaActivo(pathname, item);
                      return (
                        <Link
                          key={item.href}
                          href={item.href}
                          className={`app-nav-item ${activo ? "activo" : ""}`}
                          aria-current={activo ? "page" : undefined}
                        >
                          {item.label}
                        </Link>
                      );
                    })}
                  </nav>
                ) : null}
              </div>
            );
          })}
          {me ? (
            <div className="app-nav-seccion app-nav-pie">
              <Link
                href="/cuenta"
                className={`app-nav-item ${pathname === "/cuenta" ? "activo" : ""}`}
                style={{ display: "flex", alignItems: "center", gap: 8 }}
              >
                <Avatar src={perfil?.avatar} nombre={nombre} size={24} />
                Mi perfil
              </Link>
            </div>
          ) : null}
        </aside>

        <main className="app-main">
          <div className="app-main-contenido">{children}</div>
        </main>
      </div>
    </>
  );
}
