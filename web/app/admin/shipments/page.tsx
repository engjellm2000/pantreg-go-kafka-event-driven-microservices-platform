import { Suspense } from "react";
import { PageHeader } from "@/components/ui/primitives";
import { allowed } from "../staff";
import { requirePermission } from "../staff-session";
import { ShipmentsBoard } from "./shipments-board";

export const metadata = { title: "Dërgesat · Paneli i administrimit" };

export default async function AdminShipmentsPage() {
  const staff = await requirePermission("shipments.read");
  return (
    <>
      <PageHeader
        eyebrow="Puna e ditës"
        title="Dërgesat"
        description="Paketat sipas gjendjes. Ato që presin më gjatë dalin të parat."
      />
      <Suspense>
        <ShipmentsBoard canMove={allowed(staff.role, "shipments.move")} canOpenOrders={allowed(staff.role, "orders.read")} />
      </Suspense>
    </>
  );
}
