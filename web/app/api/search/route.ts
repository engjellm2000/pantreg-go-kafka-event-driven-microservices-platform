import { applyCorrelationHeaders } from "../correlation";

const searchParameters = [
  "q",
  "category",
  "brand",
  "merchantId",
  "merchantType",
  "currency",
  "minPrice",
  "maxPrice",
  "onSale",
  "sort",
  "limit",
  "offset",
  "cursor",
  "includeMetadata",
] as const;

const searchRequestTimeoutMs = 3_000;

function jsonError(message: string, status: number) {
  return Response.json({ error: message }, { status });
}

export async function GET(request: Request) {
  const incoming = new URL(request.url).searchParams;
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const target = new URL("/v1/search", gateway);
  for (const key of searchParameters) {
    const value = incoming.get(key);
    if (value !== null) target.searchParams.set(key, value);
  }

  try {
    const signal = AbortSignal.any([request.signal, AbortSignal.timeout(searchRequestTimeoutMs)]);
    const headers = new Headers();
    applyCorrelationHeaders(request, headers);
    const response = await fetch(target, { headers, cache: "no-store", signal });
    // The search index carries every field a product card shows, so results
    // pass through unchanged.
    const body = await response.text();
    return new Response(body, {
      status: response.status,
      headers: {
        "content-type": response.headers.get("content-type") ?? "application/json",
        "cache-control": "no-store",
        "x-next-cursor": response.headers.get("x-next-cursor") ?? "",
      },
    });
  } catch {
    return jsonError("Kërkimi nuk është i disponueshëm tani.", 503);
  }
}
