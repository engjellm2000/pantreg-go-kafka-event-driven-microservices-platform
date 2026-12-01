import { readLimitedRequestText } from "../../../request-limits";
import { applyCorrelationHeaders } from "../../../correlation";

const orderIdPattern = /^[A-Za-z0-9_-]{1,128}$/;

async function forward(request: Request, upstreamPath: string) {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
  applyCorrelationHeaders(request, headers);
  let body: string | undefined;
  if (request.method === "POST") {
    const limited = await readLimitedRequestText(request);
    if (!limited.ok) return Response.json({ error: limited.error }, { status: limited.status });
    body = limited.text;
    headers.set("content-type", "application/json");
    const key = request.headers.get("idempotency-key");
    if (key) headers.set("idempotency-key", key);
  }
  try {
    const response = await fetch(`${gateway}${upstreamPath}`, {
      method: request.method, headers, body, cache: "no-store", signal: AbortSignal.timeout(28_000),
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return Response.json({ error: "Payment administration is temporarily unavailable." }, { status: 503 });
  }
}

export async function GET(request: Request, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  if (path.join("/") !== "reconciliation") return Response.json({ error: "not found" }, { status: 404 });
  return forward(request, "/v1/admin/payments/reconciliation");
}

/** Card refunds go through the bank (refund); others are recorded after payout (manual-refund). */
export async function POST(request: Request, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  if (path.length !== 2 || !orderIdPattern.test(path[0]) || !["refund", "manual-refund"].includes(path[1])) {
    return Response.json({ error: "not found" }, { status: 404 });
  }
  if (!request.headers.get("idempotency-key")) return Response.json({ error: "Idempotency-Key is required" }, { status: 400 });
  return forward(request, `/v1/admin/payments/${encodeURIComponent(path[0])}/${path[1]}`);
}
