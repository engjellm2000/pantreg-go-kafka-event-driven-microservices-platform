import table from "./staff-permissions.json" with { type: "json" };

/** What a staff role may do; the same table the services enforce (platform/staff). */
export type Permission =
  | "overview" | "orders.read" | "fraud.decide" | "shipments.read" | "shipments.move"
  | "returns.read" | "returns.review" | "returns.receive" | "refunds.manage" | "payouts.manage"
  | "sellers.read" | "sellers.moderate" | "catalog.moderate" | "reviews.moderate" | "staff.manage" | "audit.read";

/** Queues whose waiting items show as a badge on their section. */
export type CountKey = "fraud" | "returns" | "refunds" | "listings" | "reviews" | "sellers" | "payouts" | "shipments";
export type Counts = Partial<Record<CountKey, number | "50+">>;

export type SectionGroup = "daily" | "money" | "market" | "admin";
export type Section = { slug: string; href: string; label: string; group: SectionGroup; permission: Permission; countKey?: CountKey };

export const groups: { id: SectionGroup; label: string }[] = [
  { id: "daily", label: "Puna e ditës" },
  { id: "money", label: "Paratë" },
  { id: "market", label: "Tregu" },
  { id: "admin", label: "Administrimi" },
];

export const sections: Section[] = [
  { slug: "overview", href: "/admin", label: "Përmbledhja", group: "daily", permission: "overview" },
  { slug: "orders", href: "/admin/orders", label: "Porositë", group: "daily", permission: "orders.read" },
  { slug: "fraud", href: "/admin/fraud", label: "Shqyrtimi", group: "daily", permission: "fraud.decide", countKey: "fraud" },
  { slug: "shipments", href: "/admin/shipments", label: "Dërgesat", group: "daily", permission: "shipments.read", countKey: "shipments" },
  { slug: "returns", href: "/admin/returns", label: "Kthimet", group: "daily", permission: "returns.read", countKey: "returns" },
  { slug: "refunds", href: "/admin/refunds", label: "Rimbursimet", group: "money", permission: "refunds.manage", countKey: "refunds" },
  { slug: "payouts", href: "/admin/payouts", label: "Pagesat e shitësve", group: "money", permission: "payouts.manage", countKey: "payouts" },
  { slug: "sellers", href: "/admin/sellers", label: "Shitësit", group: "market", permission: "sellers.moderate", countKey: "sellers" },
  { slug: "listings", href: "/admin/listings", label: "Produktet", group: "market", permission: "catalog.moderate", countKey: "listings" },
  { slug: "reviews", href: "/admin/reviews", label: "Vlerësimet", group: "market", permission: "reviews.moderate", countKey: "reviews" },
  { slug: "coupons", href: "/admin/coupons", label: "Kuponat", group: "market", permission: "catalog.moderate" },
  { slug: "landing", href: "/admin/landing", label: "Faqja kryesore", group: "market", permission: "catalog.moderate" },
  { slug: "staff", href: "/admin/staff", label: "Stafi", group: "admin", permission: "staff.manage" },
  { slug: "activity", href: "/admin/activity", label: "Aktiviteti", group: "admin", permission: "audit.read" },
];

export const roleLabels: Record<string, string> = {
  SUPER_ADMIN: "Super administrator",
  ADMIN: "Administrator",
  SUPPORT_AGENT: "Mbështetja e klientëve",
  FINANCE_AGENT: "Financa",
  WAREHOUSE_AGENT: "Magazina",
};

const permissions: Readonly<Record<string, readonly string[]>> = table;

export function isStaff(role: string): boolean {
  return Object.hasOwn(permissions, role);
}

export function allowed(role: string, permission: Permission): boolean {
  return isStaff(role) && permissions[role].includes(permission);
}

export function sectionsFor(role: string): Section[] {
  return sections.filter((section) => allowed(role, section.permission));
}

/** The section a console path belongs to: the longest matching href. */
export function currentSection(pathname: string, visible: Section[]): Section | undefined {
  return visible
    .filter((section) => pathname === section.href || (section.href !== "/admin" && pathname.startsWith(`${section.href}/`)))
    .sort((a, b) => b.href.length - a.href.length)[0];
}

/** A queue badge: the number waiting, or "50+" once a full page is waiting. */
export function capCount(count: number, more: boolean): number | "50+" {
  return count > 50 || (count === 50 && more) ? "50+" : count;
}

export type StaffGate =
  | { state: "anonymous" }
  | { state: "customer" }
  | { state: "unavailable" }
  | { state: "mfa"; email: string }
  | { state: "staff"; role: string; email: string; displayName: string };

/** Who is asking for the console, from the identity service's /v1/auth/me answer. */
export function gateFrom(status: number, me: unknown): StaffGate {
  if (status === 401) return { state: "anonymous" };
  if (status >= 500) return { state: "unavailable" };
  if (status !== 200 || typeof me !== "object" || me === null) return { state: "customer" };
  const { role, email, displayName, mfaRequired } = me as Record<string, unknown>;
  if (typeof role !== "string" || !isStaff(role)) return { state: "customer" };
  const address = typeof email === "string" ? email : "";
  if (mfaRequired === true) return { state: "mfa", email: address };
  return { state: "staff", role, email: address, displayName: typeof displayName === "string" && displayName ? displayName : address };
}
