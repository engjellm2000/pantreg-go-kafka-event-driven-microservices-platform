import { readLimitedRequestText } from "../request-limits";
import { applyCorrelationHeaders } from "../correlation";

const wishlistRequestTimeoutMs = 5_000;

function jsonError(error: string, status: number) {
  return Response.json({ error }, { status });
}

export async function GET(request: Request) {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/wishlists`, {
      headers,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(wishlistRequestTimeoutMs)]),
    });
    return new Response(response.body, {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return jsonError("Wishlist is temporarily unavailable.", 503);
  }
}

export async function POST(request: Request) {
  const limited = await readLimitedRequestText(request);
  if (!limited.ok) return jsonError(limited.error, limited.status);
  let payload: unknown;
  try {
    payload = JSON.parse(limited.text);
  } catch {
    return jsonError("A valid wishlist is required.", 400);
  }
  if (!payload || typeof payload !== "object" || Array.isArray(payload) ||
      !Array.isArray((payload as { productIds?: unknown }).productIds) ||
      (payload as { productIds: unknown[] }).productIds.length > 100 ||
      (payload as { productIds: unknown[] }).productIds.some((id) =>
        typeof id !== "string" || !id.trim() || id.trim().length > 160)) {
    return jsonError("A valid wishlist is required.", 400);
  }

  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({
    cookie: request.headers.get("cookie") ?? "",
    "content-type": "application/json",
  });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/wishlists`, {
      method: "POST",
      headers,
      body: limited.text,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(wishlistRequestTimeoutMs)]),
    });
    return new Response(response.body, {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return jsonError("Wishlist is temporarily unavailable.", 503);
  }
}
