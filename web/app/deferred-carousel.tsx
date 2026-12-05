"use client";

import { useEffect, useRef, useState } from "react";
import type { StoreProduct } from "./cart-provider";
import HomeCarousel from "./home-carousel";
import ProductCard from "./product-card";
import styles from "./home-sections.module.css";

/**
 * A home page shelf further down the page. The server sends its products as
 * data rather than as finished cards (each card's HTML, with its image
 * sizes, links and buttons, is several times larger than the product), and
 * the cards are drawn when the shopper scrolls near. Until then each slide is
 * an empty box of a card's size, so nothing moves, with a link to the product
 * for screen readers and keyboards; if one of those links has focus when the
 * cards appear, focus moves to the same product's card.
 */
export default function DeferredCarousel({ id, label, products, previewMode }: {
  id: string;
  label: string;
  products: StoreProduct[];
  previewMode: boolean;
}) {
  const wrapper = useRef<HTMLDivElement>(null);
  const [shown, setShown] = useState(false);
  const focusedIndex = useRef<number | null>(null);

  useEffect(() => {
    const element = wrapper.current;
    if (shown || !element) return;
    const observer = new IntersectionObserver((entries) => {
      if (!entries.some((entry) => entry.isIntersecting)) return;
      const focused = document.activeElement?.closest<HTMLElement>("[data-placeholder-index]");
      focusedIndex.current = focused && element.contains(focused) ? Number(focused.dataset.placeholderIndex) : null;
      setShown(true);
    }, { rootMargin: "800px 0px" });
    observer.observe(element);
    return () => observer.disconnect();
  }, [shown]);

  useEffect(() => {
    if (!shown || focusedIndex.current === null) return;
    const product = products[focusedIndex.current];
    focusedIndex.current = null;
    if (!product) return;
    wrapper.current
      ?.querySelector<HTMLElement>(`a[href="/products/${encodeURIComponent(product.id)}"]:not([tabindex="-1"])`)
      ?.focus();
  }, [shown, products]);

  return (
    <div ref={wrapper}>
      <HomeCarousel id={id} label={label}>
        {products.map((product, index) => shown
          ? <ProductCard key={product.id} product={product} previewMode={previewMode} />
          : (
            <div key={product.id} className={styles.cardPlaceholder}>
              <a className="sr-only" href={`/products/${encodeURIComponent(product.id)}`} data-placeholder-index={index}>
                {product.name}
              </a>
            </div>
          ))}
      </HomeCarousel>
    </div>
  );
}
