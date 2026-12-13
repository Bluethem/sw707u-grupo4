import { iniciales } from "@/lib/perfil";

export function Avatar({ src, nombre, size = 32 }: { src?: string | null; nombre: string; size?: number }) {
  const base: React.CSSProperties = {
    width: size,
    height: size,
    borderRadius: "50%",
    flex: `0 0 ${size}px`,
    objectFit: "cover",
    border: "1px solid var(--color-stone-border)",
  };
  if (src) {
    // eslint-disable-next-line @next/next/no-img-element
    return <img src={src} alt={`Foto de ${nombre}`} style={base} />;
  }
  return (
    <span
      aria-hidden
      style={{
        ...base,
        display: "inline-flex",
        alignItems: "center",
        justifyContent: "center",
        background: "var(--color-sky-wash)",
        color: "var(--color-cyan-edge)",
        fontSize: Math.round(size * 0.38),
        fontWeight: 600,
      }}
    >
      {iniciales(nombre)}
    </span>
  );
}
