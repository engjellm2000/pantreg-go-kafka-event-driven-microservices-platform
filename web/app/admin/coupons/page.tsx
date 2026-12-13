import { PageHeader } from "@/components/ui/primitives";
import { Coupons } from "../admin-tools";
import { requirePermission } from "../staff-session";

export const metadata = { title: "Kuponat · Paneli i administrimit" };

export default async function AdminCouponsPage() {
  await requirePermission("catalog.moderate");
  return (
    <>
      <PageHeader eyebrow="Tregu" title="Kuponat" description="Krijo kode zbritjeje për fushata dhe çaktivizoji kur mbarojnë." />
      <section className="admin-panel"><Coupons /></section>
    </>
  );
}
