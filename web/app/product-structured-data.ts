import type { StoreProduct } from "./cart-provider";

/**
 * schema.org Product data for a product page, so search engines can show the
 * price, availability and rating in results. Built from what the page shows;
 * a field is left out rather than guessed when its source is unavailable.
 */

export type Availability = "in_stock" | "out_of_stock" | "unknown";
export type RatingSummary = { average: number; count: number };

type ProductFields = Pick<StoreProduct,
  "id" | "name" | "priceMinor" | "currency" | "merchantName" | "imageUrls" | "brandName" | "description" | "category">;

export function productStructuredData(
  product: ProductFields & { sku?: string },
  options: { baseUrl: string; availability: Availability; rating?: RatingSummary | null },
) {
  const url = `${options.baseUrl}/products/${encodeURIComponent(product.id)}`;
  const images = (product.imageUrls ?? []).filter((image) => /^https?:\/\//.test(image));
  return {
    "@context": "https://schema.org",
    "@type": "Product",
    name: product.name,
    url,
    ...(images.length ? { image: images } : {}),
    ...(product.description ? { description: product.description } : {}),
    ...(product.sku ? { sku: product.sku } : {}),
    ...(product.brandName ? { brand: { "@type": "Brand", name: product.brandName } } : {}),
    category: product.category.split(">").map((segment) => segment.trim()).join(" > "),
    offers: {
      "@type": "Offer",
      url,
      price: (product.priceMinor / 100).toFixed(2),
      priceCurrency: product.currency,
      itemCondition: "https://schema.org/NewCondition",
      ...(options.availability !== "unknown" ? {
        availability: options.availability === "in_stock" ? "https://schema.org/InStock" : "https://schema.org/OutOfStock",
      } : {}),
      seller: { "@type": "Organization", name: product.merchantName },
    },
    // Google ignores ratings without reviews; leave it out until there are some.
    ...(options.rating && options.rating.count > 0 ? {
      aggregateRating: {
        "@type": "AggregateRating",
        ratingValue: options.rating.average.toFixed(1),
        reviewCount: options.rating.count,
        bestRating: "5",
        worstRating: "1",
      },
    } : {}),
  };
}

/** JSON for a <script type="application/ld+json">: "<" is escaped so no value can close the tag. */
export function jsonLd(value: unknown): string {
  return JSON.stringify(value).replace(/</g, "\\u003c");
}

const gateway = () => process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";

/** Stock for the product data, cached like the page; "unknown" when untracked or unreachable. */
export async function loadAvailability(productId: string): Promise<Availability> {
  try {
    const response = await fetch(`${gateway()}/v1/stock/${encodeURIComponent(productId)}`, {
      next: { revalidate: 60 }, signal: AbortSignal.timeout(2_000),
    });
    if (!response.ok) return "unknown";
    const stock = await response.json() as { tracked?: unknown; available?: unknown };
    if (stock.tracked !== true) return "unknown";
    return stock.available === true ? "in_stock" : "out_of_stock";
  } catch {
    return "unknown";
  }
}

/** Average rating and count of approved reviews, or null when unavailable. */
export async function loadRating(productId: string): Promise<RatingSummary | null> {
  try {
    const response = await fetch(`${gateway()}/v1/reviews/summary?productIds=${encodeURIComponent(productId)}`, {
      next: { revalidate: 300 }, signal: AbortSignal.timeout(2_000),
    });
    if (!response.ok) return null;
    const body = await response.json() as { items?: { productId?: unknown; average?: unknown; count?: unknown }[] };
    const item = body.items?.find((entry) => entry.productId === productId);
    return item && typeof item.average === "number" && typeof item.count === "number"
      ? { average: item.average, count: item.count }
      : null;
  } catch {
    return null;
  }
}
