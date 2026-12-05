"use client";

import { useEffect, useState } from "react";
import type { StoreProduct } from "./cart-provider";
import { SectionHeading } from "./home-carousel";
import ProductCard, { ProductGrid } from "./product-card";
import discovery from "./product-discovery.module.css";
import styles from "./bought-together.module.css";
import { whenIdle } from "./when-idle";

/**
 * "Often bought together": products that were in the same paid orders as the
 * given ones (a product page passes its product, the cart its lines). Loads
 * once the page is idle and stays hidden until there is enough order history.
 */
export default function BoughtTogether({ productIds, title, description, idPrefix }: {
  productIds: string[];
  title: string;
  description?: string;
  idPrefix: string;
}) {
  const key = [...new Set(productIds)].sort().join(",");
  const [result, setResult] = useState<{ key: string; products: StoreProduct[] }>({ key: "", products: [] });

  useEffect(() => {
    if (!key) return;
    let active = true;
    const cancel = whenIdle(() => {
      fetch(`/api/bought-together?ids=${encodeURIComponent(key)}`)
        .then(async (response) => response.ok ? (await response.json() as { items?: StoreProduct[] }).items ?? [] : [])
        .then((products) => { if (active) setResult({ key, products }); })
        .catch(() => undefined);
    });
    return () => { active = false; cancel(); };
  }, [key]);

  // Products already in the list (a cart line added meanwhile) are not offered.
  const products = result.key === key ? result.products.filter((product) => !productIds.includes(product.id)) : [];
  if (products.length === 0) return null;
  return (
    <section className={styles.section} aria-labelledby={`${idPrefix}-title`}>
      <SectionHeading id={`${idPrefix}-title`} title={title} description={description} />
      <ProductGrid className={discovery.wideGrid}>
        {products.map((product) => <ProductCard key={product.id} product={product} />)}
      </ProductGrid>
    </section>
  );
}
