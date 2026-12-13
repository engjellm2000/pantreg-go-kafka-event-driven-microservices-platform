import { Suspense } from "react";
import { PageHeader } from "@/components/ui/primitives";
import { requirePermission } from "../staff-session";
import { SellersPanel } from "./sellers-panel";

export const metadata = { title: "Shitësit · Paneli i administrimit" };

export default async function AdminSellersPage() {
  await requirePermission("sellers.moderate");
  return (
    <>
      <PageHeader
        eyebrow="Tregu"
        title="Shitësit"
        description="Mirato dyqanet e reja, pezullo ato që shkelin rregullat dhe riktheji kur zgjidhet problemi."
      />
      <Suspense>
        <SellersPanel />
      </Suspense>
    </>
  );
}
