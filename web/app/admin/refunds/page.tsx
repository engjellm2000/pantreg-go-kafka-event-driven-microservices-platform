import { PageHeader } from "@/components/ui/primitives";
import { allowed } from "../staff";
import { requirePermission } from "../staff-session";
import { RefundsPanel } from "./refunds-panel";

export const metadata = { title: "Rimbursimet · Paneli i administrimit" };

export default async function AdminRefundsPage() {
  const staff = await requirePermission("refunds.manage");
  return (
    <>
      <PageHeader
        eyebrow="Paratë"
        title="Rimbursimet"
        description="Kthimet e pranuara që presin paratë. Kartat rimbursohen përmes bankës; pagesat në dorë me transfertë."
      />
      <RefundsPanel canOpenOrders={allowed(staff.role, "orders.read")} />
    </>
  );
}
