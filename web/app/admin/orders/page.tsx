import { Suspense } from "react";
import { PageHeader } from "@/components/ui/primitives";
import { requirePermission } from "../staff-session";
import { OrdersSearch } from "./orders-search";

export const metadata = { title: "Porositë · Paneli i administrimit" };

export default async function AdminOrdersPage() {
  await requirePermission("orders.read");
  return (
    <>
      <PageHeader
        eyebrow="Puna e ditës"
        title="Porositë"
        description="Gjej një porosi me numrin e saj, emailin ose telefonin e klientit."
      />
      <Suspense>
        <OrdersSearch />
      </Suspense>
    </>
  );
}
