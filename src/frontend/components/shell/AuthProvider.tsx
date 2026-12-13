"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { ApiError, apiFetch } from "@/lib/api";
import { clearToken, getRol, getToken, setRol as cacheRol } from "@/lib/auth";
import { olvidarPerfil } from "@/lib/perfil";
import type { RolUsuario, UsuarioItem } from "@/lib/usuarios";
export type MeResponse = {
  usuario: UsuarioItem;
  empresa: { razon_social: string; ruc: string } | null;
  rol: RolUsuario;
};

export type AuthError = {
  status: number;
  message: string;
  retryAfterSeconds?: number;
};

type AuthContextValue = {
  me: MeResponse | null;
  rol: RolUsuario | null;
  loading: boolean;
  error: AuthError | null;
  refresh: () => Promise<MeResponse | null>;
  logout: () => Promise<void>;
  updateUsuario: (usuario: UsuarioItem) => void;
};

const AuthContext = createContext<AuthContextValue | null>(null);

// Deduplica la llamada a /auth/me incluso con StrictMode o varios consumidores.
let inflight: Promise<MeResponse> | null = null;

function fetchMe(): Promise<MeResponse> {
  if (!inflight) {
    inflight = apiFetch<MeResponse>("/api/v1/auth/me").finally(() => {
      inflight = null;
    });
  }
  return inflight;
}

function aError(e: unknown): AuthError {
  if (e instanceof ApiError) {
    return { status: e.status, message: e.message, retryAfterSeconds: e.retryAfterSeconds };
  }
  return { status: 0, message: "No se pudo conectar con el servidor" };
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const router = useRouter();
  const [me, setMe] = useState<MeResponse | null>(null);
  const [rol, setRol] = useState<RolUsuario | null>(() => getRol() as RolUsuario | null);
  const [loading, setLoading] = useState(() => getToken() !== null);
  const [error, setError] = useState<AuthError | null>(null);

  const refresh = useCallback(async (): Promise<MeResponse | null> => {
    if (!getToken()) {
      setMe(null);
      setRol(null);
      setError(null);
      setLoading(false);
      return null;
    }
    setLoading(true);
    setError(null);
    try {
      const data = await fetchMe();
      setMe(data);
      setRol(data.rol);
      cacheRol(data.rol);
      return data;
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        clearToken();
        setMe(null);
        setRol(null);
        return null;
      }
      setError(aError(e));
      return null;
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const logout = useCallback(async () => {
    try {
      await apiFetch("/api/v1/auth/logout", { method: "POST" });
    } catch {
      /* la sesión pudo expirar */
    }
    clearToken();
    olvidarPerfil();
    setMe(null);
    setRol(null);
    setError(null);
    router.replace("/login");
  }, [router]);

  const updateUsuario = useCallback((usuario: UsuarioItem) => {
    setMe((actual) => (actual ? { ...actual, usuario, rol: usuario.rol } : actual));
    setRol(usuario.rol);
    cacheRol(usuario.rol);
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({ me, rol, loading, error, refresh, logout, updateUsuario }),
    [me, rol, loading, error, refresh, logout, updateUsuario],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth debe usarse dentro de AuthProvider");
  }
  return ctx;
}
