import { applyCorrelationHeaders } from "../../correlation";

/** Forwards a product view or add-to-cart signal (see product-interactions.ts). */
export async function POST(request: Request) {
  const text = await request.text();
  if (text.length > 512) return new Response(null, { status: 413 });
  let payload: unknown;
  try {
    payload = JSON.parse(text);
  } catch {
    return new Response(null, { status: 400 });
  }
  const { productId, kind } = (payload ?? {}) as { productId?: unknown; kind?: unknown };
  if (typeof productId !== "string" || !productId || productId.length > 160 || (kind !== "view" && kind !== "cart")) {
    return new Response(null, { status: 400 });
  }
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({ "content-type": "application/json" });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/analytics/interactions`, {
      method: "POST", headers, body: JSON.stringify({ productId, kind }), cache: "no-store", signal: AbortSignal.timeout(3_000),
    });
    return new Response(null, { status: response.ok ? 204 : response.status });
  } catch {
    return new Response(null, { status: 503 });
  }
}
