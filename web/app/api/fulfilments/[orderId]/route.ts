import { applyCorrelationHeaders } from "../../correlation";

const fulfilmentRequestTimeoutMs = 5_000;

export async function GET(
  request: Request,
  context: { params: Promise<{ orderId: string }> },
) {
  const { orderId } = await context.params;
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers();
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("cookie", cookie);
  applyCorrelationHeaders(request, headers);
  try {
    const signal = AbortSignal.any([request.signal, AbortSignal.timeout(fulfilmentRequestTimeoutMs)]);
    const response = await fetch(`${gateway}/v1/fulfilments/${encodeURIComponent(orderId)}`, {
      headers,
      cache: "no-store",
      signal,
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return Response.json({ error: "Fulfilment service is temporarily unavailable." }, { status: 503 });
  }
}
