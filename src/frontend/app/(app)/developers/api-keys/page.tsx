import { ApiKeysPanel } from "@/components/developers/ApiKeysPanel";
import { RequireRole } from "@/components/shell/RequireRole";

export default function DevelopersApiKeysPage() {
  return (
    <RequireRole roles={["desarrollador", "superadmin"]}>
      <ApiKeysPanel />
    </RequireRole>
  );
}
