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
    <small className="block text-[12px] leading-snug text-muted">
      {full ? reference : "Çmim referencë · oferta lokale e pakonfirmuar"}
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
    <span className="flex flex-col gap-0.5">
      <strong className="tabular text-[18px] font-bold text-ink">{formatPrice(product.priceMinor, product.currency)}</strong>
      <PriceReferenceNote product={product} full={fullReference} />
    </span>
  );
}
