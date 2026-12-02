import { applyCorrelationHeaders } from "../../correlation";
import { linkToken } from "./token";

const trackRequestTimeoutMs = 5_000;

/** One order, from the signed tracking link in an order email (no sign-in). */
export async function GET(request: Request) {
  const token = linkToken(request);
  if (!token) {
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
