"use client";

import { useRouter } from "next/navigation";
import { useEffect, type ReactNode } from "react";
import { homePathForRol } from "@/lib/auth";
import { AuthErrorPanel } from "./AuthErrorPanel";
import { useAuth } from "./AuthProvider";

type Props = {
  roles: string[];
  children: ReactNode;
};

/** Exige una sesión con uno de los roles indicados; si no, redirige a su home. */
export function RequireRole({ roles, children }: Props) {
  const router = useRouter();
  const { me, loading, error, refresh } = useAuth();
  const rolesKey = roles.join(",");

  useEffect(() => {
    if (loading) return;
    if (!me) {
      if (!error || error.status === 401 || error.status === 403) {
        router.replace("/login");
      }
      return;
    }
    if (!rolesKey.split(",").includes(me.rol)) {
      router.replace(homePathForRol(me.rol));
    }
  }, [loading, me, error, rolesKey, router]);

  if (loading) return null;
  if (!me) {
    if (error && error.status !== 401 && error.status !== 403) {
      return <AuthErrorPanel error={error} onRetry={() => void refresh()} />;
    }
    return null;
  }
  if (!rolesKey.split(",").includes(me.rol)) return null;
  return <>{children}</>;
}
