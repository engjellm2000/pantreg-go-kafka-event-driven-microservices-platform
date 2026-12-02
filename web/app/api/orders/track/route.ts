import { applyCorrelationHeaders } from "../../correlation";

const trackRequestTimeoutMs = 5_000;
// Tokens are "<base64url>.<base64url>"; anything else is not worth a request.
const tokenPattern = /^[A-Za-z0-9_-]{1,400}\.[A-Za-z0-9_-]{1,100}$/;

/** One order, from the signed tracking link in an order email (no sign-in). */
export async function GET(request: Request) {
  const token = new URL(request.url).searchParams.get("t") ?? "";
  if (!tokenPattern.test(token)) {
    return Response.json({ error: "tracking link is invalid or has expired" }, { status: 404 });
  }
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers();
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/order-tracking?t=${encodeURIComponent(token)}`, {
      headers,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(trackRequestTimeoutMs)]),
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: {
        "content-type": response.headers.get("content-type") ?? "application/json",
        "cache-control": "no-store",
      },
    });
  } catch {
    return Response.json({ error: "Order service is temporarily unavailable." }, { status: 503 });
  }
}
