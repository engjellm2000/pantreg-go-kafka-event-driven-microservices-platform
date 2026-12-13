import { Suspense } from "react";
import { PageHeader } from "@/components/ui/primitives";
import { requirePermission } from "../staff-session";
import { ActivityLog } from "./activity-log";

export const metadata = { title: "Aktiviteti · Paneli i administrimit" };

export default async function AdminActivityPage() {
  await requirePermission("audit.read");
  return (
    <>
      <PageHeader
        eyebrow="Administrimi"
        title="Aktiviteti"
        description="Kush bëri çfarë në panel: vendimet, rimbursimet, pagesat dhe ndryshimet e roleve."
      />
      <Suspense>
        <ActivityLog />
      </Suspense>
    </>
  );
}
