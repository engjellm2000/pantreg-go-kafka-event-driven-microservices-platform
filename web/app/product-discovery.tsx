"use client";

import { useEffect, useState } from "react";
import type { StoreProduct } from "./cart-provider";
import { safeProductImageUrls } from "./product-images";
import ProductCard, { ProductGrid } from "./product-card";
import { SectionHeading } from "./home-carousel";
import styles from "./product-discovery.module.css";
import { whenIdle } from "./when-idle";

const recentProductsKey = "shopclass-recent-products";
const maxRecentProducts = 8;
const visibleRecentProducts = 6;

function isStoreProduct(value: unknown): value is StoreProduct {
  if (!value || typeof value !== "object") return false;
  const product = value as Record<string, unknown>;
  return (
    typeof product.id === "string" &&
    typeof product.name === "string" &&
    typeof product.priceMinor === "number" &&
    Number.isFinite(product.priceMinor) &&
    product.priceMinor >= 0 &&
    typeof product.currency === "string" &&
    typeof product.merchantName === "string" &&
    (product.merchantType === "OWN" || product.merchantType === "PARTNER") &&
    typeof product.category === "string"
  );
}

function readRecentProducts(): StoreProduct[] {
  try {
    const parsed: unknown = JSON.parse(window.localStorage.getItem(recentProductsKey) ?? "[]");
    if (!Array.isArray(parsed)) return [];
    return parsed.filter(isStoreProduct).map((product) => ({
      ...product,
      imageUrls: safeProductImageUrls(product.imageUrls),
    })).slice(0, maxRecentProducts);
  } catch {
    return [];
  }
}

function ProductCards({ products, previewMode = false }: { products: StoreProduct[]; previewMode?: boolean }) {
  return (
    <ProductGrid className={styles.wideGrid}>
      {products.map((product) => (
        <ProductCard key={product.id} product={product} previewMode={previewMode} />
      ))}
    </ProductGrid>
  );
}
export default function ProductDiscovery({
  currentProduct,
  relatedProducts = [],
  recentTitle = "Shikuar së fundmi",
  recentDescription = "Produktet që ke parë në këtë pajisje.",
  recommendationsTitle = "Mund të të pëlqejnë",
  recommendationsDescription = "Zgjedhje të ngjashme sipas kategorisë, shitësit dhe çmimit.",
  idPrefix = "product-discovery",
  previewMode = false,
}: {
  currentProduct?: StoreProduct;
  relatedProducts?: StoreProduct[];
  recentTitle?: string;
  recentDescription?: string;
  recommendationsTitle?: string;
  recommendationsDescription?: string;
  idPrefix?: string;
  previewMode?: boolean;
}) {
  const [recentProducts, setRecentProducts] = useState<StoreProduct[]>([]);

  useEffect(() => {
    const updateRecentProducts = () => {
      const recent = readRecentProducts();
      setRecentProducts(currentProduct
        ? recent.filter((product) => product.id !== currentProduct.id).slice(0, visibleRecentProducts)
        : recent.slice(0, visibleRecentProducts));
    };

    const handleStorage = (event: StorageEvent) => {
      if (event.key === recentProductsKey || event.key === null) updateRecentProducts();
    };

    // Below the fold and not urgent: read and record recently viewed products
    // once the page is idle.
    const cancel = whenIdle(() => {
      const recent = readRecentProducts();
      if (currentProduct) {
        const updated = [
          currentProduct,
          ...recent.filter((product) => product.id !== currentProduct.id),
        ].slice(0, maxRecentProducts);
        try {
          window.localStorage.setItem(recentProductsKey, JSON.stringify(updated));
        } catch {
          // The current page still works when browser storage is unavailable.
        }
      }
      updateRecentProducts();
      window.addEventListener("storage", handleStorage);
    });
    return () => {
      cancel();
      window.removeEventListener("storage", handleStorage);
    };
  }, [currentProduct]);

  const recentProductIds = new Set(recentProducts.map((product) => product.id));
  const recommendations = relatedProducts
    .filter((product) => product.id !== currentProduct?.id && !recentProductIds.has(product.id))
    .slice(0, 6);

  function clearRecentProducts() {
    try {
      window.localStorage.removeItem(recentProductsKey);
    } catch {
      // The visible history can still be cleared for this page.
    }
    setRecentProducts([]);
  }

  return (
    <div className={styles.sections}>
      {recentProducts.length > 0 && (
        <section aria-labelledby={`${idPrefix}-recent-title`}>
          <SectionHeading
            id={`${idPrefix}-recent-title`}
            title={recentTitle}
            description={recentDescription}
            action={
              <button className={styles.clearHistory} type="button" onClick={clearRecentProducts}>
                Pastro historikun
              </button>
            }
          />
          <ProductCards products={recentProducts} previewMode={previewMode} />
        </section>
      )}
      {recommendations.length > 0 && (
        <section aria-labelledby={`${idPrefix}-related-title`}>
          <SectionHeading
            id={`${idPrefix}-related-title`}
            title={recommendationsTitle}
            description={recommendationsDescription}
          />
          <ProductCards products={recommendations} previewMode={previewMode} />
        </section>
      )}
    </div>
  );
}
