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
import styles from "./product-card.module.css";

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
    <div className={styles.priceLine}>
      <span className={cn(styles.price, discount ? styles.priceDeal : styles.priceRegular, size === "lg" ? styles.priceLarge : styles.priceSmall)}>
        {formatPrice(product.priceMinor, product.currency)}
      </span>
      {discount > 0 && product.compareAtPriceMinor && (
        <span className={cn(styles.compareAt, size === "lg" ? styles.compareAtLarge : styles.compareAtSmall)}>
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
  eager = false,
}: {
  product: StoreProduct;
  previewMode?: boolean;
  className?: string;
  showCart?: boolean;
  /** One of the first cards on screen: its image loads first (see ProductArtwork). */
  eager?: boolean;
}) {
  const href = `/products/${encodeURIComponent(product.id)}`;
  const lean = clientProduct(product);
  const discount = discountPercent(product);
  const delivery = deliveryEstimateLabel(product);

  return (
    <article className={cn(`${styles.card} group`, className)}>
      <div className={styles.media}>
        <Link href={href} className={styles.mediaLink} tabIndex={-1} aria-hidden="true">
          <ProductArtwork product={lean} eager={eager} />
        </Link>
        <div className={styles.badges}>
          {discount > 0 && <Badge tone="deal">-{discount}%</Badge>}
        </div>
        <div className={styles.favourite}>
          <FavoriteButton product={lean} compact />
        </div>
      </div>
      <div className={styles.body}>
        {product.brandName && (
          <p className={styles.brand}>{product.brandName}</p>
        )}
        <h3 className={styles.name}>
          <Link href={href} className={styles.nameLink}>
            {product.name}
          </Link>
        </h3>
        <CardRating productId={product.id} />
        <ProductPriceLine product={product} />
        <p className={styles.vatNote}>TVSH e përfshirë</p>
        <div className={styles.meta}>
          <p className={styles.seller}>
            {product.merchantType === "OWN" && <BadgeCheck className={styles.sellerIcon} aria-hidden="true" />}
            <span className={styles.sellerText}>
              <span className={styles.sellerLabel}>Shitet nga </span>
              <span className={styles.sellerName}>{product.merchantName}</span>
            </span>
          </p>
          {delivery && (
            <p className={styles.delivery}>
              <Truck className={styles.deliveryIcon} aria-hidden="true" />
              {delivery}
            </p>
          )}
        </div>
        {showCart && (
          <div className={styles.addToCart}>
            <CartButton product={lean} compact disabled={previewMode} size="sm" />
          </div>
        )}
      </div>
    </article>
  );
}

export function ProductGrid({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <div className={cn(styles.grid, className)}>
      {children}
    </div>
  );
}
