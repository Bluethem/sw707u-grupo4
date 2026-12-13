"use client";

import { useEffect, useState } from "react";
import { apiFetch } from "@/lib/api";
import { homePathForRol } from "@/lib/auth";
import { rutasDelMenu } from "@/lib/navegacion";
import type { RolUsuario } from "@/lib/usuarios";

export type Preferencias = {
  /** Página que se abre al iniciar sesión. */
  pagina_inicio?: string;
  /** Secciones del menú lateral que el usuario dejó cerradas. */
  menu_cerrado?: string[];
  /** Al entrar a una página, abrir solo la sección donde está. */
  menu_solo_actual?: boolean;
};

export type Perfil = { avatar: string | null; preferencias: Preferencias };

// Almacén compartido: el menú, la barra superior y Mi cuenta ven el mismo perfil.
let actual: Perfil | null = null;
let cargando: Promise<Perfil> | null = null;
const oyentes = new Set<(p: Perfil) => void>();

function publicar(p: Perfil) {
  actual = p;
  oyentes.forEach((fn) => fn(p));
}

function normalizar(p: { avatar?: string | null; preferencias?: unknown }): Perfil {
  const prefs = p.preferencias && typeof p.preferencias === "object" ? (p.preferencias as Preferencias) : {};
  return { avatar: p.avatar ?? null, preferencias: prefs };
}

export function cargarPerfil(forzar = false): Promise<Perfil> {
  if (actual && !forzar) return Promise.resolve(actual);
  if (!cargando) {
    cargando = apiFetch<{ avatar: string | null; preferencias: unknown }>("/api/v1/auth/me/perfil")
      .then((p) => {
        const n = normalizar(p);
        publicar(n);
        return n;
      })
      .finally(() => {
        cargando = null;
      });
  }
  return cargando;
}

/** Guarda foto ("" la quita) y/o preferencias (se combinan con las actuales). */
export async function guardarPerfil(cambio: { avatar?: string; preferencias?: Preferencias }): Promise<Perfil> {
  const body: Record<string, unknown> = {};
  if (cambio.avatar !== undefined) body.avatar = cambio.avatar;
  if (cambio.preferencias) body.preferencias = { ...(actual?.preferencias ?? {}), ...cambio.preferencias };
  const p = normalizar(await apiFetch("/api/v1/auth/me/perfil", { method: "PUT", body }));
  publicar(p);
  return p;
}

export function olvidarPerfil() {
  actual = null;
}

export function usePerfil(): Perfil | null {
  const [p, setP] = useState<Perfil | null>(actual);
  useEffect(() => {
    oyentes.add(setP);
    if (!actual) void cargarPerfil().catch(() => undefined);
    else setP(actual);
    return () => {
      oyentes.delete(setP);
    };
  }, []);
  return p;
}

/** A dónde ir al iniciar sesión: la página elegida si el rol puede abrirla. */
export async function destinoInicial(rol: RolUsuario): Promise<string> {
  try {
    const p = await cargarPerfil(true);
    const elegida = p.preferencias.pagina_inicio;
    if (elegida && rutasDelMenu(rol).some((r) => r.href === elegida)) return elegida;
  } catch {
    // sin perfil: página por defecto
  }
  return homePathForRol(rol);
}

/** Reduce una imagen a un cuadrado de 160 px en JPEG para usarla como foto. */
export function reducirImagen(archivo: File, lado = 160): Promise<string> {
  return new Promise((resolve, reject) => {
    if (!archivo.type.startsWith("image/")) {
      reject(new Error("Elige una imagen (PNG, JPEG o WebP)"));
      return;
    }
    const url = URL.createObjectURL(archivo);
    const img = new Image();
    img.onload = () => {
      const canvas = document.createElement("canvas");
      canvas.width = lado;
      canvas.height = lado;
      const ctx = canvas.getContext("2d");
      if (!ctx) {
        URL.revokeObjectURL(url);
        reject(new Error("El navegador no pudo procesar la imagen"));
        return;
      }
      const corte = Math.min(img.width, img.height);
      ctx.drawImage(img, (img.width - corte) / 2, (img.height - corte) / 2, corte, corte, 0, 0, lado, lado);
      URL.revokeObjectURL(url);
      resolve(canvas.toDataURL("image/jpeg", 0.85));
    };
    img.onerror = () => {
      URL.revokeObjectURL(url);
      reject(new Error("No se pudo leer la imagen"));
    };
    img.src = url;
  });
}

export function iniciales(nombre: string): string {
  const partes = nombre.trim().split(/\s+/).filter(Boolean);
  return ((partes[0]?.[0] ?? "") + (partes[1]?.[0] ?? "")).toUpperCase() || "?";
}
