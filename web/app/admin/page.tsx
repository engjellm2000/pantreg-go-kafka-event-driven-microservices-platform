import { Overview } from "./overview";
import { allowed, sectionsFor } from "./staff";
import { requirePermission } from "./staff-session";

export default async function AdminOverviewPage() {
  const staff = await requirePermission("overview");
  const queues = sectionsFor(staff.role).filter((section) => section.countKey);
  return <Overview displayName={staff.displayName} queues={queues} showOrders={allowed(staff.role, "orders.read")} />;
}
