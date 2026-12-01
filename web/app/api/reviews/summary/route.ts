import { applyCorrelationHeaders } from "../../correlation";

const maxProducts = 60;
const productIdPattern = /^[A-Za-z0-9._:-]{1,160}$/;

// Ratings for many products in one call (product cards on listing pages).
// Responses are cached for a minute: ratings change only when a review is
// approved, and a page of cards shares the same request.
export async function GET(request: Request) {
  const ids = [...new Set((new URL(request.url).searchParams.get("ids") ?? "")
    .split(",")
    .map((id) => id.trim())
    .filter(Boolean))]
    .sort();
  if (ids.length === 0) return Response.json({ items: [] });
  if (ids.length > maxProducts || !ids.every((id) => productIdPattern.test(id))) {
    return Response.json({ error: "Up to 60 valid product IDs are required." }, { status: 400 });
  }

  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers();
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/reviews/summary?productIds=${encodeURIComponent(ids.join(","))}`, {
      headers,
      next: { revalidate: 60 },
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(3_000)]),
    });
    if (!response.ok) return Response.json({ items: [] }, { status: response.status >= 500 ? 503 : response.status });
    return new Response(await response.text(), { headers: { "content-type": "application/json" } });
  } catch {
    return Response.json({ items: [] }, { status: 503 });
  }
}
