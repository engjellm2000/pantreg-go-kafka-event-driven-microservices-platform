import { PageHeader } from "@/components/ui/primitives";
import { UserRoles } from "../admin-tools";
import { requirePermission } from "../staff-session";

export const metadata = { title: "Stafi · Paneli i administrimit" };

export default async function AdminStaffPage() {
  await requirePermission("staff.manage");
  return (
    <>
      <PageHeader eyebrow="Administrimi" title="Stafi" description="Jep ose hiq rolet e stafit. Çdo ndryshim regjistrohet te Aktiviteti." />
      <section className="admin-panel"><UserRoles /></section>
    </>
  );
}
