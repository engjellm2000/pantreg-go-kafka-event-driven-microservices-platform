import { getProduct } from "../../catalog";
import { clientProduct } from "../../client-product";

const maxInputs = 20;

/**
 * "Often bought together" for a product page (?ids=one) or a cart (?ids=a,b,…):
 * the products the analytics service found most often in the same paid
 * orders, with the fields a product card needs. Products no longer published
 * are left out. Empty when there is not enough order history yet.
 */
export async function GET(request: Request) {
  const params = new URL(request.url).searchParams;
  const ids = [...new Set((params.get("ids") ?? "").split(",").map((id) => id.trim()).filter(Boolean))];
  const limit = Math.min(Math.max(Number(params.get("limit")) || 4, 1), 8);
  if (ids.length === 0 || ids.length > maxInputs || ids.some((id) => id.length > 160)) {
    return Response.json({ error: "Provide 1 to 20 product IDs." }, { status: 400 });
  }
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const target = new URL("/v1/analytics/bought-together", gateway);
  target.searchParams.set("productIds", ids.join(","));
  target.searchParams.set("limit", String(limit));
  try {
    const response = await fetch(target, { next: { revalidate: 300 }, signal: AbortSignal.timeout(3_000) });
    if (!response.ok) return Response.json({ items: [] });
    const body = await response.json() as { items?: { productId?: unknown }[] };
    const productIds = (body.items ?? []).map((item) => item.productId).filter((id): id is string => typeof id === "string");
    const products = await Promise.all(productIds.map((id) => getProduct(id)));
    const items = products
      .filter((result) => !result.previewMode && result.product)
      .map((result) => clientProduct(result.product!));
    return Response.json({ items }, { headers: { "cache-control": "public, max-age=300" } });
  } catch {
    return Response.json({ items: [] });
  }
}
