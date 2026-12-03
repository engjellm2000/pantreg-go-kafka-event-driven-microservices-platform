import type { StoreProduct } from "./cart-provider";
import Link from "next/link";
import { cn } from "@/lib/cn";
import styles from "./product-identity.module.css";

export default function ProductIdentity({
  product,
  compact = false,
}: {
  product: Pick<StoreProduct, "brandName" | "merchantId" | "merchantName" | "merchantType">;
  compact?: boolean;
}) {
  return (
    <p className={cn(styles.identity, compact ? styles.small : styles.large)}>
      {product.brandName && (
        <span>Marka <strong className={styles.strong}>{product.brandName}</strong></span>
      )}
      <span>
        Shitet nga{" "}
        <strong className={styles.strong}>
          {product.merchantType === "PARTNER" && product.merchantId ? (
            <Link className={styles.merchantLink} href={`/merchants/${encodeURIComponent(product.merchantId)}`}>
              {product.merchantName}
            </Link>
          ) : product.merchantName}
        </strong>
      </span>
    </p>
  );
}
