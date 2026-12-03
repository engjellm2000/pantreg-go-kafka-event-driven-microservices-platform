import Link from "next/link";
import { BadgeCheck, Truck } from "@/components/icons";
import { Badge } from "@/components/ui/primitives";
import { cn } from "@/lib/cn";
import CartButton from "./cart-button";
import type { StoreProduct } from "./cart-provider";
import FavoriteButton from "./favorite-button";
import { formatPrice } from "./format-price";
import ProductArtwork from "./product-artwork";
import CardRating from "./card-rating";
import { clientProduct } from "./client-product";

export function discountPercent(product: Pick<StoreProduct, "priceMinor" | "compareAtPriceMinor">) {
  const compareAt = product.compareAtPriceMinor;
  if (!compareAt || compareAt <= product.priceMinor) return 0;
  return Math.round(((compareAt - product.priceMinor) / compareAt) * 100);
}

export function deliveryEstimateLabel(product: Pick<StoreProduct, "estimatedDeliveryMinBusinessDays" | "estimatedDeliveryMaxBusinessDays">) {
  const min = product.estimatedDeliveryMinBusinessDays;
  const max = product.estimatedDeliveryMaxBusinessDays;
  if (!min && !max) return null;
  if (min && max && min !== max) return `Arrin për ${min}–${max} ditë pune`;
  return `Arrin për ${max ?? min} ditë pune`;
}

export function ProductPriceLine({
  product,
  size = "md",
}: {
  product: Pick<StoreProduct, "priceMinor" | "currency" | "compareAtPriceMinor">;
  size?: "md" | "lg";
}) {
  const discount = discountPercent(product);
  return (
    <div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
      <span className={cn("tabular font-bold tracking-tight", discount ? "text-cta-700" : "text-ink", size === "lg" ? "text-[30px] leading-9" : "text-[18px] leading-6")}>
        {formatPrice(product.priceMinor, product.currency)}
      </span>
      {discount > 0 && product.compareAtPriceMinor && (
        <span className={cn("tabular text-muted line-through", size === "lg" ? "text-base" : "text-[13px]")}>
          <span className="sr-only">Çmimi i mëparshëm </span>
          {formatPrice(product.compareAtPriceMinor, product.currency)}
        </span>
      )}
    </div>
  );
}

export default function ProductCard({
  product,
  previewMode = false,
  className,
  showCart = true,
}: {
  product: StoreProduct;
  previewMode?: boolean;
  className?: string;
  showCart?: boolean;
}) {
  const href = `/products/${encodeURIComponent(product.id)}`;
  const lean = clientProduct(product);
  const discount = discountPercent(product);
  const delivery = deliveryEstimateLabel(product);

  return (
    <article className={cn("group relative flex min-w-0 flex-col overflow-hidden rounded-lg border border-line bg-surface transition-shadow hover:shadow-raised", className)}>
      <div className="relative aspect-square border-b border-line">
        <Link href={href} className="absolute inset-0" tabIndex={-1} aria-hidden="true">
          <ProductArtwork product={lean} />
        </Link>
        <div className="pointer-events-none absolute left-2 top-2 flex flex-col items-start gap-1">
          {discount > 0 && <Badge tone="deal">-{discount}%</Badge>}
        </div>
        <div className="absolute right-2 top-2 z-10">
          <FavoriteButton product={lean} compact />
        </div>
      </div>
      <div className="flex flex-1 flex-col gap-1.5 p-3 sm:p-3.5">
        {product.brandName && (
          <p className="truncate text-[12px] font-semibold uppercase tracking-wide text-muted">{product.brandName}</p>
        )}
        <h3 className="line-clamp-2 min-h-[2.6em] text-[14px] font-medium leading-[1.3] text-ink">
          <Link href={href} className="after:absolute after:inset-0 after:content-[''] hover:text-brand-700 focus-visible:outline-none group-has-[a:focus-visible]:underline">
            {product.name}
          </Link>
        </h3>
        <CardRating productId={product.id} />
        <ProductPriceLine product={product} />
        <p className="text-[12px] text-muted">TVSH e përfshirë</p>
        <div className="mt-auto space-y-1 pt-1 text-[12.5px]">
          <p className="flex min-w-0 items-center gap-1 text-ink-soft">
            {product.merchantType === "OWN" && <BadgeCheck className="size-3.5 shrink-0 text-brand-600" aria-hidden="true" />}
            <span className="truncate">
              <span className="text-muted">Shitet nga </span>
              <span className="font-medium">{product.merchantName}</span>
            </span>
          </p>
          {delivery && (
            <p className="flex items-center gap-1 text-success-700">
              <Truck className="size-3.5 shrink-0" aria-hidden="true" />
              {delivery}
            </p>
          )}
        </div>
        {showCart && (
          <div className="relative z-10 pt-2">
            <CartButton product={lean} compact disabled={previewMode} size="sm" />
          </div>
        )}
      </div>
    </article>
  );
}

export function ProductGrid({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <div className={cn("grid grid-cols-2 gap-3 sm:gap-4 md:grid-cols-3 xl:grid-cols-4", className)}>
      {children}
    </div>
  );
}
