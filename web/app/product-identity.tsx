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
    <p className={`flex flex-wrap gap-x-3 gap-y-0.5 text-muted ${compact ? "text-[12.5px]" : "text-[13.5px]"}`}>
      {product.brandName && (
        <span>Marka <strong className="font-semibold text-ink-soft">{product.brandName}</strong></span>
      )}
      <span>
        Shitet nga{" "}
        <strong className="font-semibold text-ink-soft">
          {product.merchantType === "PARTNER" && product.merchantId ? (
            <Link className="text-brand-700 hover:underline" href={`/merchants/${encodeURIComponent(product.merchantId)}`}>
              {product.merchantName}
            </Link>
          ) : product.merchantName}
        </strong>
      </span>
    </p>
  );
}
