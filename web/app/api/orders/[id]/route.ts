import { applyCorrelationHeaders } from "../../correlation";

const orderRequestTimeoutMs = 5_000;

function jsonError(error: string, status: number) {
  return Response.json({ error }, { status });
}

export async function GET(request: Request, { params }: { params: Promise<{ id: string }> }) {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const { id } = await params;
  if (!id.trim()) return jsonError("A valid order ID is required.", 400);
  try {
    const signal = AbortSignal.any([request.signal, AbortSignal.timeout(orderRequestTimeoutMs)]);
    const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
    applyCorrelationHeaders(request, headers);
    const response = await fetch(`${gateway}/v1/orders/${encodeURIComponent(id)}`, {
      headers,
      cache: "no-store",
      signal,
    });
    return new Response(response.body, {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return jsonError("Order service is temporarily unavailable.", 503);
  }
}
