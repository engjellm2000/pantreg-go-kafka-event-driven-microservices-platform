import type { StoreProduct } from "./cart-provider";
import Link from "next/link";

export default function ProductIdentity({
  product,
  compact = false,
}: {
  product: Pick<StoreProduct, "brandName" | "merchantId" | "merchantName" | "merchantType">;
  compact?: boolean;
}) {
  return (
    <p className={`product-identity${compact ? " compact" : ""}`}>
      {product.brandName && (
        <span><small>Marka</small><strong>{product.brandName}</strong></span>
      )}
      <span>
        <small>Shitet nga</small>
        <strong>
          {product.merchantType === "PARTNER" && product.merchantId ? (
            <Link className="product-merchant-link" href={`/merchants/${encodeURIComponent(product.merchantId)}`}>
              {product.merchantName}
            </Link>
          ) : product.merchantName}
        </strong>
      </span>
    </p>
  );
}
