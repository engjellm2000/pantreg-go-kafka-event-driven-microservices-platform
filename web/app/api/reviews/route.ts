import { readLimitedRequestText } from "../request-limits";
import { applyCorrelationHeaders } from "../correlation";

const reviewRequestTimeoutMs = 5_000;

function jsonError(error: string, status: number) {
  return Response.json({ error }, { status });
}

export async function GET(request: Request) {
  const search = new URL(request.url).searchParams;
  const productId = search.get("productId")?.trim() ?? "";
  if (productId && productId.length > 160) return jsonError("A valid product ID is required.", 400);
  const path = productId
    ? `/v1/reviews/product/${encodeURIComponent(productId)}`
    : "/v1/reviews/mine";
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}${path}`, {
      headers,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(reviewRequestTimeoutMs)]),
    });
    return new Response(response.body, {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return jsonError("Review service is temporarily unavailable.", 503);
  }
}

export async function POST(request: Request) {
  const limited = await readLimitedRequestText(request);
  if (!limited.ok) return jsonError(limited.error, limited.status);
  try {
    const payload: unknown = JSON.parse(limited.text);
    if (!payload || typeof payload !== "object" || Array.isArray(payload)) {
      return jsonError("A valid review is required.", 400);
    }
  } catch {
    return jsonError("A valid review is required.", 400);
  }

  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({
    cookie: request.headers.get("cookie") ?? "",
    "content-type": "application/json",
  });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/reviews`, {
      method: "POST",
      headers,
      body: limited.text,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(reviewRequestTimeoutMs)]),
    });
    return new Response(response.body, {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return jsonError("Review service is temporarily unavailable.", 503);
  }
}
