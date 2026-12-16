"use client";

import { useEffect, useState } from "react";
import { apiFetch } from "@/lib/api";

const EVENTO = "ff-logo-empresa";
let cache: { empresa: string; logo: string | null } | null = null;

/** Logo de la empresa del usuario (admin y cajero). null si no tiene. */
export function useLogoEmpresa(empresaID: string | undefined): string | null {
  const [logo, setLogo] = useState<string | null>(
    cache && cache.empresa === empresaID ? cache.logo : null,
  );
  useEffect(() => {
    if (!empresaID) return;
    let vivo = true;
    const cargar = () =>
      apiFetch<{ logo: string | null }>("/api/v1/empresas/me/logo")
        .then((r) => {
          cache = { empresa: empresaID, logo: r.logo };
          if (vivo) setLogo(r.logo);
        })
        .catch(() => undefined);
    if (!cache || cache.empresa !== empresaID) void cargar();
    const alCambiar = (ev: Event) => {
      const nuevo = (ev as CustomEvent<string | null>).detail;
      cache = { empresa: empresaID, logo: nuevo };
      setLogo(nuevo);
    };
    window.addEventListener(EVENTO, alCambiar);
    return () => {
      vivo = false;
      window.removeEventListener(EVENTO, alCambiar);
    };
  }, [empresaID]);
  return logo;
}

/** Guarda (o quita con null) el logo y avisa a la barra superior. */
export async function guardarLogoEmpresa(logo: string | null): Promise<void> {
  await apiFetch("/api/v1/empresas/me/logo", { method: "PUT", body: { logo } });
  window.dispatchEvent(new CustomEvent(EVENTO, { detail: logo }));
}

/**
 * Reduce el logo para que su lado mayor sea como máximo `lado` px, sin
 * recortarlo. Usa PNG (conserva la transparencia) y, si pesa mucho, JPEG.
 */
export function reducirLogo(archivo: File, lado = 320): Promise<string> {
  return new Promise((resolve, reject) => {
    if (!/^image\/(png|jpeg|webp)$/.test(archivo.type)) {
      reject(new Error("Elige una imagen PNG, JPEG o WebP"));
      return;
    }
    const url = URL.createObjectURL(archivo);
    const img = new Image();
    img.onload = () => {
      const escala = Math.min(1, lado / Math.max(img.width, img.height));
      const canvas = document.createElement("canvas");
      canvas.width = Math.max(1, Math.round(img.width * escala));
      canvas.height = Math.max(1, Math.round(img.height * escala));
      const ctx = canvas.getContext("2d");
      URL.revokeObjectURL(url);
      if (!ctx) {
        reject(new Error("El navegador no pudo procesar la imagen"));
        return;
      }
      ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
      let datos = canvas.toDataURL("image/png");
      if (datos.length > 180 * 1024) {
        const blanco = document.createElement("canvas");
        blanco.width = canvas.width;
        blanco.height = canvas.height;
        const c2 = blanco.getContext("2d");
        if (c2) {
          c2.fillStyle = "#ffffff";
          c2.fillRect(0, 0, blanco.width, blanco.height);
          c2.drawImage(canvas, 0, 0);
          datos = blanco.toDataURL("image/jpeg", 0.85);
        }
      }
      resolve(datos);
    };
    img.onerror = () => {
      URL.revokeObjectURL(url);
      reject(new Error("No se pudo leer la imagen"));
    };
    img.src = url;
  });
}
