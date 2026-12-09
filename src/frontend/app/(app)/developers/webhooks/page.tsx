import { WebhooksPanel } from "@/components/developers/WebhooksPanel";
import { RequireRole } from "@/components/shell/RequireRole";

export default function DevelopersWebhooksPage() {
  return (
    <RequireRole roles={["desarrollador", "superadmin"]}>
      <WebhooksPanel />
    </RequireRole>
  );
}
