import type { RolUsuario } from "@/lib/usuarios";

export type NavItem = { href: string; label: string; exact?: boolean };
export type Seccion = { titulo: string; items: NavItem[] };

export function seccionesPara(rol: RolUsuario | null): Seccion[] {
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
      { href: "/admin/periodos", label: "Periodos tributarios" },
      { href: "/admin/auditoria", label: "Auditoría" },
    ],
  };
  const configuracion: Seccion = {
    titulo: "Configuración",
    items: [
      { href: "/admin/empresa", label: "Empresa" },
      { href: "/admin/configuracion", label: "Configuración" },
      { href: "/admin/consulta-ruc", label: "Consulta RUC (APIs)" },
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
      return [{ titulo: "Operación", items: [{ href: "/caja", label: "Caja" }, { href: "/catalogo", label: "Catálogo" }, { href: "/comprobantes", label: "Comprobantes" }] }];
    case "desarrollador":
      return [desarrollo];
    case "administrador":
      return [operacion, gestion, analisis, configuracion];
    case "superadmin":
      return [
        {
          titulo: "Plataforma",
          items: [
            { href: "/plataforma/inicio", label: "Inicio y tareas" },
            { href: "/plataforma/solicitudes", label: "Solicitudes" },
            { href: "/plataforma/consulta-ruc", label: "Consulta RUC" },
            { href: "/plataforma/empresas", label: "Empresas" },
            { href: "/plataforma/usuarios", label: "Usuarios" },
            { href: "/plataforma/catalogos", label: "Catálogos SUNAT" },
            { href: "/plataforma/tributario", label: "Regímenes y cronograma" },
            { href: "/plataforma/parametros", label: "Parámetros" },
            { href: "/plataforma/auditoria", label: "Auditoría" },
          ],
        },
      ];
    default:
      return [];
  }
}

/** Rutas del menú que puede abrir un rol (sin repetidos). */
export function rutasDelMenu(rol: RolUsuario | null): { href: string; label: string }[] {
  const vistas = new Set<string>();
  const out: { href: string; label: string }[] = [];
  for (const seccion of seccionesPara(rol)) {
    for (const item of seccion.items) {
      if (!vistas.has(item.href)) {
        vistas.add(item.href);
        out.push({ href: item.href, label: `${seccion.titulo} · ${item.label}` });
      }
    }
  }
  return out;
}
