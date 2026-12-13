import { Suspense } from "react";
import { PageHeader } from "@/components/ui/primitives";
import { allowed } from "../staff";
import { requirePermission } from "../staff-session";
import { ReturnsPanel } from "./returns-panel";

export const metadata = { title: "Kthimet · Paneli i administrimit" };

export default async function AdminReturnsPage() {
  const staff = await requirePermission("returns.read");
  return (
    <>
      <PageHeader
        eyebrow="Puna e ditës"
        title="Kthimet"
        description="Kërkesat e klientëve për kthim: shqyrtoji, pastaj shëno mallin kur të arrijë."
      />
      <Suspense>
        <ReturnsPanel
          canReview={allowed(staff.role, "returns.review")}
          canReceive={allowed(staff.role, "returns.receive")}
          canOpenOrders={allowed(staff.role, "orders.read")}
        />
      </Suspense>
    </>
  );
}
