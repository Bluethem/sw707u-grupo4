"use client";

import { useRouter } from "next/navigation";
import { useEffect, type ReactNode } from "react";
import { AuthErrorPanel } from "./AuthErrorPanel";
import { useAuth } from "./AuthProvider";

export function RequireAuth({ children }: { children: ReactNode }) {
  const router = useRouter();
  const { me, loading, error, refresh } = useAuth();

  useEffect(() => {
    if (loading) return;
    if (!me && (!error || error.status === 401 || error.status === 403)) {
      router.replace("/login");
    }
  }, [loading, me, error, router]);

  if (loading) return null;
  if (!me) {
    if (error && error.status !== 401 && error.status !== 403) {
      return <AuthErrorPanel error={error} onRetry={() => void refresh()} />;
    }
    return null;
  }
  return <>{children}</>;
}
