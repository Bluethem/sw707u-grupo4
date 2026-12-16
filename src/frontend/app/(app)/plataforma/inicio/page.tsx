import { TareasPanel } from "@/components/shell/TareasPanel";

export default function PlataformaInicioPage() {
  return (
    <>
      <h1
        style={{
          margin: "0 0 16px",
          fontSize: "var(--text-subheading)",
          fontFamily: "var(--font-family-display)",
          fontWeight: "var(--font-weight-regular)",
        }}
      >
        Inicio de la plataforma
      </h1>
      <TareasPanel titulo="Tareas para mantener el sistema funcionando" />
    </>
  );
}
