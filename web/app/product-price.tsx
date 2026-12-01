import { formatPrice } from "./format-price";
import type { StoreProduct } from "./cart-provider";

export function PriceReferenceNote({
  product,
  full = false,
}: {
  product: Pick<StoreProduct, "details">;
  full?: boolean;
}) {
  const reference = product.details?.["Çmimi referencë"];
  if (!reference) return null;

  return (
    <small className="price-reference-note">
      {full ? reference : "Referencë Apple Ireland · oferta lokale e pakonfirmuar"}
    </small>
  );
}

export default function ProductPrice({
  product,
  fullReference = false,
}: {
  product: Pick<StoreProduct, "priceMinor" | "currency" | "details">;
  fullReference?: boolean;
}) {
  return (
    <span className="product-price-block">
      <strong>{formatPrice(product.priceMinor, product.currency)}</strong>
      <PriceReferenceNote product={product} full={fullReference} />
    </span>
  );
}
