/**
 * The admin console's allow-list: which browser requests to /api/admin/...
 * reach which gateway endpoint. Anything not listed here is refused.
 */
export type AdminRoute = { upstream: string; bodyLimit: number; method?: string; body?: string };

// The BFF's usual request limit (request-limits.ts); the homepage draft is larger.
const actionBodyLimit = 32 * 1024;
const homepageDraftLimit = 128 * 1024;
const idPattern = /^[A-Za-z0-9_-]{1,128}$/;
const queryKeys = ["q", "status", "cursor", "orderId", "sellerId", "actor", "action", "targetType", "targetId"];

type Rule = {
  method: string;
  path: string[]; // literal segments, or ":id"
  upstream: (ids: string[]) => string;
  bodyLimit?: number;
  rewrite?: { method: string; body: string };
};

const read = (path: string, upstream: Rule["upstream"]): Rule => ({ method: "GET", path: path.split("/"), upstream });
const act = (method: string, path: string, upstream: Rule["upstream"], bodyLimit = actionBodyLimit): Rule =>
  ({ method, path: path.split("/"), upstream, bodyLimit });

// Order matters: "orders/summary" is listed before "orders/:id".
const rules: Rule[] = [
  read("orders", () => "/v1/admin/orders"),
  read("orders/summary", () => "/v1/admin/orders/summary"),
  read("orders/:id", ([id]) => `/v1/admin/orders/${id}`),
  read("fraud/cases", () => "/v1/admin/fraud/cases"),
  read("shipments", () => "/v1/admin/shipments"),
  read("payouts", () => "/v1/admin/payouts"),
  read("audit", () => "/v1/admin/audit"),
  read("sellers", () => "/v1/admin/sellers"),
  read("sellers/:id", ([id]) => `/v1/admin/sellers/${id}`),
  read("settlements/balances", () => "/v1/settlements/balances"),
  read("commissions", () => "/v1/commissions"),
  read("homepage", () => "/v1/admin/homepage"),
  read("products", () => "/v1/admin/products"),
  read("reviews", () => "/v1/admin/reviews"),
  act("POST", "fraud/cases/:id/decision", ([id]) => `/v1/admin/fraud/cases/${id}/decision`),
  act("POST", "payouts", () => "/v1/admin/payouts"),
  act("POST", "payouts/:id/paid", ([id]) => `/v1/admin/payouts/${id}/paid`),
  act("POST", "payouts/:id/cancel", ([id]) => `/v1/admin/payouts/${id}/cancel`),
  act("POST", "sellers/:id/approve", ([id]) => `/v1/admin/sellers/${id}/approve`),
  act("POST", "sellers/:id/suspend", ([id]) => `/v1/admin/sellers/${id}/suspend`),
  act("POST", "sellers/:id/reinstate", ([id]) => `/v1/admin/sellers/${id}/reinstate`),
  act("POST", "products/:id/approve", ([id]) => `/v1/admin/products/${id}/approve`),
  act("POST", "products/:id/reject", ([id]) => `/v1/admin/products/${id}/reject`),
  act("PATCH", "shipments/:id/status", ([id]) => `/v1/admin/shipments/${id}/status`),
  act("POST", "homepage/publish", () => "/v1/admin/homepage/publish"),
  act("PUT", "homepage/draft", () => "/v1/admin/homepage/draft", homepageDraftLimit),
  // The console approves or rejects a review; the reviews service takes a PATCH with the new status.
  ...(["approve", "reject"] as const).map((decision): Rule => ({
    method: "POST",
    path: ["reviews", ":id", decision],
    upstream: ([id]) => `/v1/admin/reviews/${id}`,
    bodyLimit: 0,
    rewrite: { method: "PATCH", body: JSON.stringify({ status: decision === "approve" ? "APPROVED" : "REJECTED" }) },
  })),
];

function match(rule: Rule, path: string[]): string[] | null {
  if (rule.path.length !== path.length) return null;
  const ids: string[] = [];
  for (const [index, segment] of rule.path.entries()) {
    if (segment === ":id") {
      if (!idPattern.test(path[index])) return null;
      ids.push(path[index]);
    } else if (segment !== path[index]) {
      return null;
    }
  }
  return ids;
}

export function resolveAdminRoute(method: string, path: string[], query?: URLSearchParams): AdminRoute | null {
  const verb = method.toUpperCase();
  for (const rule of rules) {
    if (rule.method !== verb) continue;
    const ids = match(rule, path);
    if (!ids) continue;
    let upstream = rule.upstream(ids);
    if (verb === "GET" && query) {
      const kept = new URLSearchParams();
      for (const [key, value] of query) {
        if (queryKeys.includes(key) && value !== "" && !kept.has(key)) kept.set(key, value);
      }
      if (kept.size > 0) upstream += `?${kept}`;
    }
    return { upstream, bodyLimit: rule.bodyLimit ?? 0, ...rule.rewrite };
  }
  return null;
}
