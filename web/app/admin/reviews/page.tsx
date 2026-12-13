import { PageHeader } from "@/components/ui/primitives";
import { ReviewModeration } from "../review-moderation";
import { requirePermission } from "../staff-session";

export const metadata = { title: "Vlerësimet · Paneli i administrimit" };

export default async function AdminReviewsPage() {
  await requirePermission("reviews.moderate");
  return (
    <>
      <PageHeader eyebrow="Tregu" title="Vlerësimet" description="Vlerësimet e blerësve presin miratim para se të shfaqen te produkti." />
      <section className="admin-panel"><ReviewModeration /></section>
    </>
  );
}
