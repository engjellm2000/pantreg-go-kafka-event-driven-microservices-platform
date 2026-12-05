"use client";

import { useEffect, useState, type RefObject } from "react";
import CartButton from "./cart-button";
import type { StoreProduct } from "./cart-provider";
import { ProductPriceLine } from "./product-card";
import styles from "./mobile-buy-bar.module.css";

/**
 * On phones, a bar pinned to the bottom of the screen with the price and
 * "Shto në shportë", shown whenever the product page's own button is out of
 * view (below the gallery on arrival, or scrolled past). Wider screens keep
 * the buy box in view already and never show it.
 */
export default function MobileBuyBar({
  product,
  target,
}: {
  product: StoreProduct;
  target: RefObject<HTMLElement | null>;
}) {
  const [shown, setShown] = useState(false);

  useEffect(() => {
    const element = target.current;
    if (!element) return;
    const observer = new IntersectionObserver(([entry]) => setShown(!entry.isIntersecting));
    observer.observe(element);
    return () => observer.disconnect();
  }, [target]);

  return (
    // inert while hidden: off screen, it must not take keyboard focus either.
    <div className={styles.bar} data-buy-bar data-shown={shown} inert={!shown}>
      <div className={styles.inner}>
        <div className={styles.price}>
          <ProductPriceLine product={product} />
          <span className={styles.vat}>TVSH e përfshirë</span>
        </div>
        <div className={styles.button}>
          <CartButton product={product} compact size="md" />
        </div>
      </div>
    </div>
  );
}
