import { applyCorrelationHeaders } from "../correlation";

const stockRequestTimeoutMs = 3_000;

export async function GET(request: Request) {
  const productId = new URL(request.url).searchParams.get("productId")?.trim() ?? "";
  if (!productId || productId.length > 160) {
    return Response.json({ error: "A valid product ID is required." }, { status: 400 });
  }
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers();
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/stock/${encodeURIComponent(productId)}`, {
      headers,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(stockRequestTimeoutMs)]),
    });
    return new Response(response.body, {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return Response.json({ error: "Stock availability is temporarily unavailable." }, { status: 503 });
  }
}
