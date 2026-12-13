import { PageHeader } from "@/components/ui/primitives";
import { requirePermission } from "../staff-session";
import { FraudQueue } from "./fraud-queue";

export const metadata = { title: "Shqyrtimi · Paneli i administrimit" };

export default async function AdminFraudPage() {
  await requirePermission("fraud.decide");
  return (
    <>
      <PageHeader
        eyebrow="Puna e ditës"
        title="Shqyrtimi i porosive"
        description="Porositë që sistemi i ndali për kontroll. Lejoji ose refuzoji, me një shënim për vendimin."
      />
      <FraudQueue />
    </>
  );
}
