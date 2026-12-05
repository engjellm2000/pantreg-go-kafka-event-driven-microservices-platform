"use client";

import Link from "next/link";
import { ArrowRight, ArrowUpLeft, Search } from "@/components/icons";
import { formatPrice } from "./format-price";
import ProductArtwork from "./product-artwork";
import type { SearchProduct } from "./search-types";
import styles from "./search-box.module.css";

/** The search box's suggestion list; loaded when the field first gets focus. */
export default function SearchSuggestions({ ids, loading, error, optionCount, relatedQueries, suggestions, activeIndex, onPick, onShowAll, onRetry }: {
  ids: { list: string; query: (index: number) => string; product: (index: number) => string };
  loading: boolean;
  error: boolean;
  optionCount: number;
  relatedQueries: string[];
  suggestions: SearchProduct[];
  activeIndex: number;
  onPick: () => void;
  onShowAll: () => void;
  onRetry: () => void;
}) {
  return (
    <div className={styles.popup}>
      <p className={styles.status} aria-live="polite">
        {loading ? "Po kërkojmë…" : error ? "Produktet s’u ngarkuan." : optionCount ? "Sugjerime" : "Nuk gjetëm përputhje."}
      </p>
      <ul id={ids.list} role="listbox" aria-label="Sugjerime produktesh" className={styles.list}>
        {relatedQueries.length > 0 && (
          <>
            <li className={styles.groupTitle} role="presentation">Kërkime të lidhura</li>
            {relatedQueries.map((relatedQuery, index) => {
              const optionIndex = index;
              return (
                <li key={relatedQuery}>
                  <Link
                    id={ids.query(optionIndex)}
                    className={styles.suggestion}
                    href={`/search?q=${encodeURIComponent(relatedQuery)}`}
                    role="option"
                    aria-selected={activeIndex === optionIndex}
                    onClick={onPick}
                  >
                    <Search className={styles.suggestionIcon} aria-hidden="true" />
                    <span className={styles.suggestionText}>{relatedQuery}</span>
                    <ArrowUpLeft className={styles.suggestionIcon} aria-hidden="true" />
                  </Link>
                </li>
              );
            })}
          </>
        )}
        {suggestions.length > 0 && relatedQueries.length > 0 && (
          <li className={styles.productsTitle} role="presentation">Produkte që përputhen</li>
        )}
        {suggestions.map((product, index) => {
          const optionIndex = relatedQueries.length + index;
          return (
            <li key={product.id}>
              <Link
                id={ids.product(index)}
                className={styles.product}
                href={`/products/${encodeURIComponent(product.id)}`}
                role="option"
                aria-selected={activeIndex === optionIndex}
                onClick={onPick}
              >
                <span className={styles.productImage} aria-hidden="true">
                  <ProductArtwork product={product} />
                </span>
                <span className={styles.productText}>
                  <span className={styles.productName}>{product.name}</span>
                  <span className={styles.productMeta}>{product.category} · {product.merchantName}</span>
                </span>
                <span className={styles.productPrice}>{formatPrice(product.priceMinor, product.currency)}</span>
              </Link>
            </li>
          );
        })}
      </ul>
      <div className={styles.footer}>
        <button className={styles.showAll} type="button" onClick={onShowAll}>
          Shfaq të gjitha rezultatet <ArrowRight className={styles.showAllIcon} aria-hidden="true" />
        </button>
        {error && (
          <button
            className={styles.retry}
            type="button"
            onClick={onRetry}
          >
            Provo sugjerimet përsëri
          </button>
        )}
      </div>
    </div>
  );
}
