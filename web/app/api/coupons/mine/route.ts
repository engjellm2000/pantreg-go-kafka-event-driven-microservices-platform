import { applyCorrelationHeaders } from "../../correlation";

/** The signed-in customer's personal coupons (the first-order coupon). */
export async function GET(request: Request) {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/coupons/mine`, {
      headers,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(3_000)]),
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return Response.json({ error: "Coupons are temporarily unavailable." }, { status: 503 });
  }
}
