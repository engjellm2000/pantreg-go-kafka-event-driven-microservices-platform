import { applyCorrelationHeaders } from "../../../correlation";

const orderCancellationTimeoutMs = 10_000;

export async function POST(request: Request, context: { params: Promise<{ id: string }> }) {
  const { id } = await context.params;
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
    applyCorrelationHeaders(request, headers);
    const response = await fetch(`${gateway}/v1/orders/${encodeURIComponent(id)}/cancel`, {
      method: "POST",
      headers,
      cache: "no-store",
      signal: AbortSignal.timeout(orderCancellationTimeoutMs),
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return Response.json({ error: "Order service is temporarily unavailable." }, { status: 503 });
  }
}
