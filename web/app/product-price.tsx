import { formatPrice } from "./format-price";
import type { StoreProduct } from "./cart-provider";
import styles from "./product-price.module.css";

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
    <small className={styles.reference}>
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
    <span className={styles.priceBlock}>
      <strong className={styles.price}>{formatPrice(product.priceMinor, product.currency)}</strong>
      <PriceReferenceNote product={product} full={fullReference} />
    </span>
  );
}
