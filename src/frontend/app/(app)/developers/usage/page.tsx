import { UsagePanel } from "@/components/developers/UsagePanel";
import { RequireRole } from "@/components/shell/RequireRole";

export default function DevelopersUsagePage() {
  return (
    <RequireRole roles={["desarrollador", "superadmin"]}>
      <UsagePanel />
    </RequireRole>
  );
}
