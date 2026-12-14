import { EmpresaAdminForm } from "@/components/admin/EmpresaAdminForm";
import { EmpresaLogoForm } from "@/components/admin/EmpresaLogoForm";
import { SunatAdminForm } from "@/components/admin/SunatAdminForm";

export default function AdminEmpresaPage() {
  return (
    <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-32)" }}>
      <EmpresaAdminForm />
      <EmpresaLogoForm />
      <SunatAdminForm />
    </div>
  );
}
