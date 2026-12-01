import { applyCorrelationHeaders } from "../../correlation";

const stockAlertRequestTimeoutMs = 5_000;

export async function DELETE(
  request: Request,
  { params }: { params: Promise<{ productId: string }> },
) {
  const { productId } = await params;
  if (!productId.trim() || productId.length > 160) {
    return Response.json({ error: "A valid product ID is required." }, { status: 400 });
  }
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/stock-alerts/${encodeURIComponent(productId)}`, {
      method: "DELETE",
      headers,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(stockAlertRequestTimeoutMs)]),
    });
    return new Response(response.body, {
      status: response.status,
      headers: response.status === 204
        ? undefined
        : { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return Response.json({ error: "Stock alerts are temporarily unavailable." }, { status: 503 });
  }
}
