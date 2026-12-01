"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { formatPrice } from "./format-price";
import ProductArtwork from "./product-artwork";
import { isSearchSuggestionList, type SearchProduct } from "./search-types";

const laptopRelatedQueries = [
  "Laptop gaming",
  "Laptop Lenovo",
  "Çantë për laptop",
  "Gaming laptop",
  "Mbajtëse për laptop",
];

function getRelatedQueries(query: string) {
  const normalizedQuery = query
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .toLocaleLowerCase("sq")
    .trim();
  if (!normalizedQuery.includes("lap")) return [];
  return laptopRelatedQueries.filter((suggestion) =>
    suggestion
      .normalize("NFD")
      .replace(/\p{Diacritic}/gu, "")
      .toLocaleLowerCase("sq") !== normalizedQuery,
  );
}

export default function SearchBox() {
  const router = useRouter();
  const [query, setQuery] = useState("");
  const [suggestions, setSuggestions] = useState<SearchProduct[]>([]);
  const [isOpen, setIsOpen] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(false);
  const [activeIndex, setActiveIndex] = useState(-1);
  const [retry, setRetry] = useState(0);
  const blurTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const relatedQueries = getRelatedQueries(query);
  const optionCount = relatedQueries.length + suggestions.length;
  const activeDescendant = activeIndex < 0
    ? undefined
    : activeIndex < relatedQueries.length
      ? `search-query-option-${activeIndex}`
      : `search-product-option-${activeIndex - relatedQueries.length}`;

  useEffect(() => {
    const trimmed = query.trim();
    if (Array.from(trimmed).length < 2) return;

    const controller = new AbortController();
    const timer = setTimeout(async () => {
      setLoading(true);
      setError(false);
      setIsOpen(true);
      try {
        const response = await fetch(`/api/search/suggestions?q=${encodeURIComponent(trimmed)}`, {
          signal: controller.signal,
        });
        if (!response.ok) throw new Error("Suggestions request failed");
        const payload: unknown = await response.json();
        if (!isSearchSuggestionList(payload)) throw new Error("Invalid suggestions response");
        setSuggestions(payload.items);
        setIsOpen(true);
        setActiveIndex(-1);
      } catch (requestError) {
        if (requestError instanceof Error && requestError.name === "AbortError") return;
        setSuggestions([]);
        setIsOpen(true);
        setError(true);
      } finally {
        if (!controller.signal.aborted) setLoading(false);
      }
    }, 180);

    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [query, retry]);

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed = query.trim();
    if (!trimmed) return;
    if (activeIndex >= 0 && activeIndex < relatedQueries.length) {
      router.push(`/search?q=${encodeURIComponent(relatedQueries[activeIndex])}`);
      setIsOpen(false);
      return;
    }
    const activeProduct = suggestions[activeIndex - relatedQueries.length];
    if (activeIndex >= relatedQueries.length && activeProduct) {
      router.push(`/products/${encodeURIComponent(activeProduct.id)}`);
      setIsOpen(false);
      return;
    }
    router.push(`/search?q=${encodeURIComponent(trimmed)}`);
    setIsOpen(false);
  }

  function showAllResults() {
    const trimmed = query.trim();
    if (!trimmed) return;
    router.push(`/search?q=${encodeURIComponent(trimmed)}`);
    setIsOpen(false);
  }

  function handleKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === "Escape") {
      setIsOpen(false);
      setActiveIndex(-1);
      return;
    }
    if (event.key === "Home" && optionCount > 0) {
      event.preventDefault();
      setIsOpen(true);
      setActiveIndex(0);
      return;
    }
    if (event.key === "End" && optionCount > 0) {
      event.preventDefault();
      setIsOpen(true);
      setActiveIndex(optionCount - 1);
      return;
    }
    if (event.key === "ArrowDown" && optionCount > 0) {
      event.preventDefault();
      setIsOpen(true);
      setActiveIndex((current) => Math.min(current + 1, optionCount - 1));
    }
    if (event.key === "ArrowUp" && optionCount > 0) {
      event.preventDefault();
      setActiveIndex((current) => current <= 0 ? optionCount - 1 : current - 1);
    }
  }

  function handleBlur() {
    blurTimer.current = setTimeout(() => setIsOpen(false), 140);
  }

  function keepOpen() {
    if (blurTimer.current) clearTimeout(blurTimer.current);
  }

  function updateQuery(value: string) {
    setQuery(value);
    setSuggestions([]);
    setIsOpen(false);
    setActiveIndex(-1);
    if (Array.from(value.trim()).length < 2) {
      setLoading(false);
      setError(false);
    }
  }

  return (
    <form className="site-search" role="search" onSubmit={submit} onBlur={handleBlur} onFocus={keepOpen}>
      <label className="sr-only" htmlFor="site-search-input">Kërko produkte</label>
      <input
        id="site-search-input"
        className="site-search-input"
        type="search"
        autoComplete="off"
        placeholder="Kërko produkte"
        value={query}
        onChange={(event) => updateQuery(event.target.value)}
        onFocus={() => {
          if (Array.from(query.trim()).length >= 2 && optionCount > 0) setIsOpen(true);
        }}
        onKeyDown={handleKeyDown}
        role="combobox"
        aria-autocomplete="list"
        aria-expanded={isOpen}
        aria-controls={isOpen ? "site-search-suggestions" : undefined}
        aria-activedescendant={activeDescendant}
      />
      <button className="site-search-submit" type="submit" aria-label="Shfaq rezultatet e kërkimit">
        <svg aria-hidden="true" viewBox="0 0 24 24" fill="none">
          <circle cx="10.8" cy="10.8" r="6.8" />
          <path d="m16 16 4.5 4.5" />
        </svg>
      </button>
      {isOpen && (
        <div className="search-suggestions">
          <p className="search-suggestions-title" aria-live="polite">
            {loading ? "Po kërkojmë…" : error ? "Produktet s’u ngarkuan." : optionCount ? "Sugjerime" : "Nuk gjetëm përputhje."}
          </p>
          <ul id="site-search-suggestions" role="listbox" aria-label="Sugjerime produktesh">
            {relatedQueries.length > 0 && (
              <>
                <li className="search-suggestions-group" role="presentation">Kërkime të lidhura</li>
                {relatedQueries.map((relatedQuery, index) => {
                  const optionIndex = index;
                  return (
                    <li key={relatedQuery}>
                      <Link
                        id={`search-query-option-${optionIndex}`}
                        className="suggestion-query"
                        href={`/search?q=${encodeURIComponent(relatedQuery)}`}
                        role="option"
                        aria-selected={activeIndex === optionIndex}
                        onClick={() => setIsOpen(false)}
                      >
                        <span className="suggestion-query-icon" aria-hidden="true">
                          <svg viewBox="0 0 24 24" fill="none">
                            <circle cx="10.8" cy="10.8" r="6.8" />
                            <path d="m16 16 4.5 4.5" />
                          </svg>
                        </span>
                        <span className="suggestion-copy"><strong>{relatedQuery}</strong></span>
                        <span className="suggestion-query-action">Kërko</span>
                      </Link>
                    </li>
                  );
                })}
              </>
            )}
            {suggestions.length > 0 && relatedQueries.length > 0 && (
              <li className="search-suggestions-group" role="presentation">Produkte që përputhen</li>
            )}
            {suggestions.map((product, index) => {
              const optionIndex = relatedQueries.length + index;
              return (
                <li key={product.id}>
                  <Link
                    id={`search-product-option-${index}`}
                    href={`/products/${encodeURIComponent(product.id)}`}
                    role="option"
                    aria-selected={activeIndex === optionIndex}
                    onClick={() => setIsOpen(false)}
                  >
                    <span className="suggestion-thumbnail" aria-hidden="true">
                      <ProductArtwork product={product} />
                    </span>
                    <span className="suggestion-copy">
                      <strong>{product.name}</strong>
                      <small>{product.category} · {product.merchantName}</small>
                    </span>
                    <span className="suggestion-price">{formatPrice(product.priceMinor, product.currency)}</span>
                  </Link>
                </li>
              );
            })}
          </ul>
          <button className="search-all-results" type="button" onClick={showAllResults}>
            Shfaq të gjitha rezultatet <span aria-hidden="true">→</span>
          </button>
          {error && (
            <button
              className="search-suggestions-retry"
              type="button"
              onClick={() => setRetry((current) => current + 1)}
            >
              Provo sugjerimet përsëri
            </button>
          )}
        </div>
      )}
    </form>
  );
}
