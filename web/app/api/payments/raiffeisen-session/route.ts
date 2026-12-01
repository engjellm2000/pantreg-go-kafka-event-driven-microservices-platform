import { readLimitedRequestText } from "../../request-limits";
import { applyCorrelationHeaders } from "../../correlation";

const paymentRequestTimeoutMs = 28_000;

function jsonError(error: string, status: number) {
  return Response.json({ error }, { status });
}

export async function POST(request: Request) {
  let body: unknown;
  try {
    const limited = await readLimitedRequestText(request);
    if (!limited.ok) return jsonError(limited.error, limited.status);
    body = JSON.parse(limited.text);
  } catch {
    return jsonError("A valid payment request is required.", 400);
  }
  if (!body || typeof body !== "object" || !("orderId" in body) ||
      typeof body.orderId !== "string" || body.orderId.trim() === "") {
    return jsonError("A valid order is required.", 400);
  }

  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
  applyCorrelationHeaders(request, headers);
  const idempotencyKey = request.headers.get("idempotency-key");
  if (idempotencyKey) headers.set("idempotency-key", idempotencyKey);
  try {
    const signal = AbortSignal.any([request.signal, AbortSignal.timeout(paymentRequestTimeoutMs)]);
    const response = await fetch(`${gateway}/v1/payments/${encodeURIComponent(body.orderId)}/raiffeisen-session`, {
      method: "POST",
      headers,
      cache: "no-store",
      signal,
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return jsonError("Payment service is temporarily unavailable.", 503);
  }
}
