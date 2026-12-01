import { applyCorrelationHeaders } from "../../correlation";

const paymentProvidersTimeoutMs = 5_000;

export async function GET(request: Request) {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const signal = AbortSignal.any([request.signal, AbortSignal.timeout(paymentProvidersTimeoutMs)]);
    const headers = new Headers();
    applyCorrelationHeaders(request, headers);
    const response = await fetch(`${gateway}/v1/payments/providers`, { headers, cache: "no-store", signal });
    return new Response(await response.text(), {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return Response.json({ error: "Payment provider status is temporarily unavailable." }, { status: 503 });
  }
}
