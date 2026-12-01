import { applyCorrelationHeaders } from "../correlation";

const catalogPageSize = 24;
const maxPageSize = 100;
const maxOffset = 1_000_000;
const catalogRequestTimeoutMs = 3_000;

function jsonError(message: string, status: number) {
  return Response.json({ error: message }, { status });
}

export async function GET(request: Request) {
  const search = new URL(request.url).searchParams;
  const limit = Number(search.get("limit") ?? catalogPageSize);
  const offset = Number(search.get("offset") ?? 0);
  const cursor = search.get("cursor")?.trim() ?? "";
  if (!Number.isInteger(limit) || limit < 1 || limit > maxPageSize ||
      !Number.isInteger(offset) || offset < 0 || offset > maxOffset) {
    return jsonError("Invalid catalog page.", 400);
  }

  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const target = new URL("/v1/products", gateway);
  target.searchParams.set("limit", String(limit));
  if (cursor) {
    target.searchParams.set("cursor", cursor);
  } else {
    target.searchParams.set("offset", String(offset));
  }
  try {
    const headers = new Headers();
    applyCorrelationHeaders(request, headers);
    const response = await fetch(target, {
      headers,
      next: { revalidate: 60 },
      signal: AbortSignal.timeout(catalogRequestTimeoutMs),
    });
    return new Response(response.body, {
      status: response.status,
      headers: {
        "content-type": response.headers.get("content-type") ?? "application/json",
        "cache-control": "public, s-maxage=60, stale-while-revalidate=30",
        "x-has-more": response.headers.get("x-has-more") ?? "false",
        "x-next-cursor": response.headers.get("x-next-cursor") ?? "",
      },
    });
  } catch {
    return jsonError("The catalog is temporarily unavailable.", 503);
  }
}
