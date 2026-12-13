"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { useAuth } from "@/components/shell/AuthProvider";
import { destinoInicial } from "@/lib/perfil";

export default function HomePage() {
  const router = useRouter();
  const { me, loading } = useAuth();

  useEffect(() => {
    if (loading) return;
    if (!me) {
      router.replace("/login");
      return;
    }
    void destinoInicial(me.rol).then((ruta) => router.replace(ruta));
  }, [loading, me, router]);

  return null;
}
