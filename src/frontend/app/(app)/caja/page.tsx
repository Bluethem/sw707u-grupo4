"use client";

import { CajaPos } from "@/components/caja/CajaPos";

export default function CajaPage() {
  return (
    <>
      <h1
        style={{
          margin: "0 0 var(--spacing-16)",
          fontSize: "var(--text-subheading)",
          fontFamily: "var(--font-family-display)",
          fontWeight: "var(--font-weight-regular)",
        }}
      >
        Caja
      </h1>
      <CajaPos />
    </>
  );
}
