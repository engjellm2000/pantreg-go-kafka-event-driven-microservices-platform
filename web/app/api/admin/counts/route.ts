import { getStaffSession } from "@/app/admin/staff-session";
import { capCount, sectionsFor, type CountKey, type Counts } from "@/app/admin/staff";
import { applyCorrelationHeaders } from "../../correlation";

type Row = Record<string, unknown>;
type Source = { path: string; waiting: (body: unknown) => unknown[] | null };

const list = (body: unknown) => (Array.isArray(body) ? body : null);
const items = (body: unknown) => {
  const found = (body as { items?: unknown } | null)?.items;
  return Array.isArray(found) ? found : null;
};
const where = (pick: Source["waiting"], keep: (row: Row) => boolean) =>
  (body: unknown) => pick(body)?.filter((row) => typeof row === "object" && row !== null && keep(row as Row)) ?? null;

/** Where each queue's waiting items are read from. */
const sources: Record<CountKey, Source> = {
  fraud: { path: "/v1/admin/fraud/cases", waiting: items },
  shipments: { path: "/v1/admin/shipments?status=READY", waiting: items },
  returns: { path: "/v1/admin/returns?status=REQUESTED", waiting: list },
  refunds: {
    path: "/v1/admin/payments/reconciliation",
    waiting: where(items, (row) => row.providerState === "REFUND_REQUIRED" && row.status === "CAPTURED"),
  },
  payouts: { path: "/v1/admin/payouts?status=CREATED", waiting: items },
  sellers: { path: "/v1/admin/sellers", waiting: where(list, (row) => row.status === "PENDING") },
  listings: { path: "/v1/admin/products", waiting: list },
  reviews: { path: "/v1/admin/reviews", waiting: items },
};

/** How many items wait in each queue the signed-in role may see. */
export async function GET(request: Request) {
  const gate = await getStaffSession();
  if (gate.state !== "staff") return Response.json({ error: "not found" }, { status: 404 });
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
  applyCorrelationHeaders(request, headers);
  const keys = sectionsFor(gate.role).flatMap((section) => (section.countKey ? [section.countKey] : []));
  const entries = await Promise.all(keys.map(async (key) => {
    try {
      const response = await fetch(`${gateway}${sources[key].path}`, { headers, cache: "no-store", signal: AbortSignal.timeout(5_000) });
      if (!response.ok) return null;
      const body: unknown = await response.json();
      const waiting = sources[key].waiting(body);
      const more = Boolean((body as { nextCursor?: unknown } | null)?.nextCursor);
      return waiting ? ([key, capCount(waiting.length, more)] as const) : null;
    } catch {
      return null;
    }
  }));
  const counts: Counts = Object.fromEntries(entries.filter((entry) => entry !== null));
  return Response.json(counts, { headers: { "cache-control": "no-store" } });
}
