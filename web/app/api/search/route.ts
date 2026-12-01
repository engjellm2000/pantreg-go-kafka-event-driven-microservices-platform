import { applyCorrelationHeaders } from "../correlation";
import { enrichSearchItems } from "../../catalog";
import { isSearchProduct } from "../../search-types";

const searchParameters = [
  "q",
  "category",
  "brand",
  "merchantId",
  "merchantType",
  "currency",
  "minPrice",
  "maxPrice",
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
    let body: BodyInit | null = response.body;
    if (response.ok) {
      const payload: unknown = await response.json();
      if (payload && typeof payload === "object" && Array.isArray((payload as { items?: unknown }).items)) {
        const items = (payload as { items: unknown[] }).items;
        const enriched = items.every(isSearchProduct) ? await enrichSearchItems(items) : items;
        body = JSON.stringify({ ...payload, items: enriched });
      } else {
        body = JSON.stringify(payload);
      }
    }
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
