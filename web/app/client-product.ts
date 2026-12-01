import type { StoreProduct } from "./cart-provider";

const REFERENCE_PRICE_DETAIL = "Çmimi referencë";

/**
 * The product fields client components (cart, wishlist, images, recently
 * viewed) actually use. Server components pass this instead of the full
 * catalog record so descriptions and spec tables are not serialised into the
 * page payload once per card. The cart keeps only the reference-price note.
 */
export function clientProduct(product: StoreProduct): StoreProduct {
  const referencePrice = product.details?.[REFERENCE_PRICE_DETAIL];
  return {
    id: product.id,
    merchantId: product.merchantId,
    name: product.name,
    brandName: product.brandName,
    priceMinor: product.priceMinor,
    compareAtPriceMinor: product.compareAtPriceMinor,
    estimatedDeliveryMinBusinessDays: product.estimatedDeliveryMinBusinessDays,
    estimatedDeliveryMaxBusinessDays: product.estimatedDeliveryMaxBusinessDays,
    currency: product.currency,
    merchantName: product.merchantName,
    merchantType: product.merchantType,
    category: product.category,
    imageUrls: product.imageUrls?.slice(0, 1),
    ...(referencePrice ? { details: { [REFERENCE_PRICE_DETAIL]: referencePrice } } : {}),
  };
}
