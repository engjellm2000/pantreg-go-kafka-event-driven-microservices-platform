import { readLimitedRequestText } from "../../request-limits";
import { applyCorrelationHeaders } from "../../correlation";

/** Copies the signed-in shopper's cart to the server, for the cart reminder email. */
export async function PUT(request: Request) {
  const limited = await readLimitedRequestText(request);
  if (!limited.ok) return Response.json({ error: limited.error }, { status: limited.status });
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "", "content-type": "application/json" });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/carts/saved`, {
      method: "PUT",
      headers,
      body: limited.text,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(3_000)]),
    });
    return new Response(response.status === 204 ? null : await response.text(), { status: response.status });
  } catch {
    return Response.json({ error: "Cart sync is temporarily unavailable." }, { status: 503 });
  }
}
