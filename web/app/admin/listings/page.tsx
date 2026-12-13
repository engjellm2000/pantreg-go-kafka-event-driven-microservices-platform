import { PageHeader } from "@/components/ui/primitives";
import { ListingReview } from "../listing-review";
import { requirePermission } from "../staff-session";

export const metadata = { title: "Produktet · Paneli i administrimit" };

export default async function AdminListingsPage() {
  await requirePermission("catalog.moderate");
  return (
    <>
      <PageHeader eyebrow="Tregu" title="Produktet" description="Produktet që shitësit dërguan për publikim. Kontrolloji para se të dalin në faqe." />
      <section className="admin-panel"><ListingReview /></section>
    </>
  );
}
