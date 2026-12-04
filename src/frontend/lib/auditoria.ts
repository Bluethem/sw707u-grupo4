export type Cambio = { antes: unknown; despues: unknown };

export type EventoAuditoria = {
  id: number;
  creado_en: string;
  accion: string;
  recurso_tipo: string;
  recurso_id: string;
  actor: { id: string; nombre: string; email: string };
  detalle: Record<string, unknown> & { email?: string; cambios?: Record<string, Cambio>; motivo?: string };
};

export type Bitacora = { items: EventoAuditoria[]; total: number };

/** Mismas acciones que gestion/domain/auditoria.go. */
export const ACCIONES: { valor: string; nombre: string }[] = [
  { valor: "auth.login", nombre: "Inicio de sesión" },
  { valor: "auth.login_fallido", nombre: "Inicio de sesión fallido" },
  { valor: "usuario.creado", nombre: "Usuario creado" },
  { valor: "usuario.actualizado", nombre: "Usuario modificado" },
  { valor: "usuario.password_restablecida", nombre: "Contraseña restablecida" },
  { valor: "usuario.desactivado", nombre: "Usuario desactivado" },
  { valor: "usuario.activado", nombre: "Usuario reactivado" },
  { valor: "cuenta.password_cambiada", nombre: "Cambio de contraseña propia" },
  { valor: "cuenta.perfil_actualizado", nombre: "Cambio de nombre propio" },
  { valor: "empresa.actualizada", nombre: "Datos de empresa" },
];

export const NOMBRE_ACCION: Record<string, string> = Object.fromEntries(ACCIONES.map((a) => [a.valor, a.nombre]));

const CAMPO: Record<string, string> = {
  email: "correo",
  nombre: "nombre",
  rol: "rol",
  ruc: "RUC",
  razon_social: "razón social",
  domicilio_fiscal: "domicilio fiscal",
  regimen: "régimen",
  activa: "activa",
};

function valor(v: unknown): string {
  if (v === "" || v === null || v === undefined) return "(vacío)";
  if (typeof v === "boolean") return v ? "sí" : "no";
  return String(v);
}

function listaCambios(cambios: Record<string, Cambio> | undefined): string {
  if (!cambios) return "";
  return Object.entries(cambios)
    .map(([campo, c]) => `${CAMPO[campo] ?? campo}: ${valor(c.antes)} → ${valor(c.despues)}`)
    .join("; ");
}

/** Frase legible para la columna "Qué pasó". */
export function describirEvento(e: EventoAuditoria): string {
  const quien = e.detalle.email ?? "un usuario";
  switch (e.accion) {
    case "auth.login":
      return "Inició sesión";
    case "auth.login_fallido":
      return `Intento fallido (${valor(e.detalle.motivo)})`;
    case "usuario.creado":
      return `Creó a ${quien} como ${valor(e.detalle.rol)}`;
    case "usuario.actualizado":
      return `Modificó a ${quien} — ${listaCambios(e.detalle.cambios)}`;
    case "usuario.password_restablecida":
      return `Restableció la contraseña de ${quien} (se cerraron sus sesiones)`;
    case "usuario.desactivado":
      return `Desactivó a ${quien}`;
    case "usuario.activado":
      return `Reactivó a ${quien}`;
    case "cuenta.password_cambiada":
      return "Cambió su propia contraseña";
    case "cuenta.perfil_actualizado":
      return `Cambió su nombre — ${listaCambios(e.detalle.cambios)}`;
    case "empresa.actualizada":
      return `Modificó la empresa — ${listaCambios(e.detalle.cambios)}`;
    default:
      return e.accion;
  }
}

/** Acciones que conviene resaltar al revisar la bitácora. */
export function esSensible(accion: string): boolean {
  return ["auth.login_fallido", "usuario.desactivado", "usuario.password_restablecida", "empresa.actualizada"].includes(
    accion,
  );
}
