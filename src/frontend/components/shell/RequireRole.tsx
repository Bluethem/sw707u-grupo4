"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";
import { apiFetch } from "@/lib/api";
import { homePathForRol, isAuthenticated } from "@/lib/auth";

type MeResponse = {
  usuario: { email: string; nombre: string; rol: string };
  rol: string;
};

type Props = {
  roles: string[];
  children: ReactNode;
};

/** Exige una sesión con uno de los roles indicados; si no, redirige a su home. */
export function RequireRole({ roles, children }: Props) {
  const router = useRouter();
  const [allowed, setAllowed] = useState(false);
  const rolesKey = roles.join(",");

  useEffect(() => {
    if (!isAuthenticated()) {
      router.replace("/login");
      return;
    }

    let cancelled = false;
    apiFetch<MeResponse>("/api/v1/auth/me")
      .then((data) => {
        if (cancelled) return;
        if (!rolesKey.split(",").includes(data.rol)) {
          router.replace(homePathForRol(data.rol));
          return;
        }
        setAllowed(true);
      })
      .catch(() => {
        if (!cancelled) router.replace("/login");
      });

    return () => {
      cancelled = true;
    };
  }, [router, rolesKey]);

  if (!allowed) {
    return null;
  }

  return <>{children}</>;
}
