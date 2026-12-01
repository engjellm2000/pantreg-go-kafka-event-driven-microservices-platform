"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import CartButton from "./cart-button";
import type { StoreProduct } from "./cart-provider";
import ProductArtwork from "./product-artwork";
import { safeProductImageUrls } from "./product-images";
import FavoriteButton from "./favorite-button";
import ProductIdentity from "./product-identity";
import ProductPrice from "./product-price";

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
    <div className="grid discovery-grid">
      {products.map((product) => (
        <article className="product-card" key={product.id}>
          <Link
            className="product-card-link"
            href={`/products/${encodeURIComponent(product.id)}`}
            aria-label={`Shiko ${product.name}`}
          >
            <ProductArtwork product={product} />
            <span className={`merchant-badge ${product.merchantType === "OWN" ? "own" : ""}`}>
              {product.merchantType === "OWN" ? "ShopClass" : "Partner"}
            </span>
          </Link>
          <small className="product-category">{product.category}</small>
          <h3><Link href={`/products/${encodeURIComponent(product.id)}`}>{product.name}</Link></h3>
          <ProductIdentity product={product} compact />
          <div className="buy">
            <ProductPrice product={product} />
            <div className="favorite-cart-actions">
              <FavoriteButton product={product} compact />
              <CartButton product={product} compact disabled={previewMode} />
            </div>
          </div>
        </article>
      ))}
    </div>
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

    const handleStorage = (event: StorageEvent) => {
      if (event.key === recentProductsKey || event.key === null) updateRecentProducts();
    };
    window.addEventListener("storage", handleStorage);
    return () => window.removeEventListener("storage", handleStorage);
  }, [currentProduct]);

  const recentProductIds = new Set(recentProducts.map((product) => product.id));
  const recommendations = relatedProducts
    .filter((product) => product.id !== currentProduct?.id && !recentProductIds.has(product.id))
    .slice(0, 4);

  function clearRecentProducts() {
    try {
      window.localStorage.removeItem(recentProductsKey);
    } catch {
      // The visible history can still be cleared for this page.
    }
    setRecentProducts([]);
  }

  return (
    <>
      {recentProducts.length > 0 && (
        <section className="product-discovery" aria-labelledby={`${idPrefix}-recent-title`}>
          <div className="section-heading">
            <h2 id={`${idPrefix}-recent-title`}>{recentTitle}</h2>
            <p>{recentDescription}</p>
            <button className="text-button recent-products-clear" type="button" onClick={clearRecentProducts}>
              Pastro historikun
            </button>
          </div>
          <ProductCards products={recentProducts} previewMode={previewMode} />
        </section>
      )}
      {recommendations.length > 0 && (
        <section className="product-discovery" aria-labelledby={`${idPrefix}-related-title`}>
          <div className="section-heading">
            <h2 id={`${idPrefix}-related-title`}>{recommendationsTitle}</h2>
            <p>{recommendationsDescription}</p>
          </div>
          <ProductCards products={recommendations} previewMode={previewMode} />
        </section>
      )}
    </>
  );
}
