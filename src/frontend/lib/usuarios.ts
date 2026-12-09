export type RolUsuario = "administrador" | "cajero" | "desarrollador" | "superadmin";

export type UsuarioItem = {
  id: string;
  empresa_id: string;
  email: string;
  nombre: string;
  rol: RolUsuario;
  activo: boolean;
  creado_en: string;
};

export const ROL_LABEL: Record<RolUsuario, string> = {
  administrador: "Administrador",
  cajero: "Cajero",
  desarrollador: "Desarrollador",
  superadmin: "Superadmin",
};

/** Contraseña temporal legible: sin caracteres que se confunden (0/O, 1/l/I). */
export function generarPasswordTemporal(longitud = 12): string {
  const alfabeto = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789";
  const valores = new Uint32Array(longitud);
  crypto.getRandomValues(valores);
  return Array.from(valores, (v) => alfabeto[v % alfabeto.length]).join("");
}

/** Mínimo que exige la API (8 caracteres). */
export const PASSWORD_MIN = 8;
