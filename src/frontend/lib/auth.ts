const TOKEN_KEY = "flowfacture_token";
const ROL_KEY = "flowfacture_rol";

export function getToken(): string | null {
  if (typeof window === "undefined") return null;
  return sessionStorage.getItem(TOKEN_KEY);
}

export function setToken(token: string): void {
  sessionStorage.setItem(TOKEN_KEY, token);
}

/** Rol cacheado para pintar el menú correcto antes de que responda /auth/me. */
export function getRol(): string | null {
  if (typeof window === "undefined") return null;
  return sessionStorage.getItem(ROL_KEY);
}

export function setRol(rol: string): void {
  sessionStorage.setItem(ROL_KEY, rol);
}

export function clearToken(): void {
  sessionStorage.removeItem(TOKEN_KEY);
  sessionStorage.removeItem(ROL_KEY);
}

export function isAuthenticated(): boolean {
  return getToken() !== null;
}

export function homePathForRol(rol?: string): string {
  switch (rol) {
    case "desarrollador":
      return "/developers/api-keys";
    case "administrador":
      return "/admin";
    case "superadmin":
      return "/plataforma/solicitudes";
    default:
      return "/caja";
  }
}
