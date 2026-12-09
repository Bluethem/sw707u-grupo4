"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { useAuth } from "@/components/shell/AuthProvider";
import { homePathForRol } from "@/lib/auth";

export default function HomePage() {
  const router = useRouter();
  const { me, loading } = useAuth();

  useEffect(() => {
    if (loading) return;
    router.replace(me ? homePathForRol(me.rol) : "/login");
  }, [loading, me, router]);

  return null;
}
