"use client";

import { CatalogoProductos } from "@/components/catalogo/CatalogoProductos";

export default function CatalogoPage() {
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
        Catálogo de productos
      </h1>
      <CatalogoProductos />
    </>
  );
}
