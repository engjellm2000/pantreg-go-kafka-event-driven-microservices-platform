import { PageHeader } from "@/components/ui/primitives";
import { requirePermission } from "../staff-session";
import { PayoutsBoard } from "./payouts-board";

export const metadata = { title: "Pagesat te shitësit · Paneli i administrimit" };

export default async function AdminPayoutsPage() {
  await requirePermission("payouts.manage");
  return (
    <>
      <PageHeader
        eyebrow="Paratë"
        title="Pagesat te shitësit"
        description="Sa i detyrohemi çdo dyqani, pagesat që presin transfertën dhe historiku."
      />
      <PayoutsBoard />
    </>
  );
}
