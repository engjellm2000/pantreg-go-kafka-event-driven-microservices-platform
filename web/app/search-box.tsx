"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { ArrowRight, ArrowUpLeft, Search } from "@/components/icons";
import { formatPrice } from "./format-price";
import { startNavigationProgress } from "./navigation-progress";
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

export default function SearchBox({ idSuffix = "" }: { idSuffix?: string }) {
  const ids = {
    input: `site-search-input${idSuffix}`,
    list: `site-search-suggestions${idSuffix}`,
    query: (index: number) => `search-query-option${idSuffix}-${index}`,
    product: (index: number) => `search-product-option${idSuffix}-${index}`,
  };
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
      ? ids.query(activeIndex)
      : ids.product(activeIndex - relatedQueries.length);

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
      startNavigationProgress();
      router.push(`/search?q=${encodeURIComponent(relatedQueries[activeIndex])}`);
      setIsOpen(false);
      return;
    }
    const activeProduct = suggestions[activeIndex - relatedQueries.length];
    if (activeIndex >= relatedQueries.length && activeProduct) {
      startNavigationProgress();
      router.push(`/products/${encodeURIComponent(activeProduct.id)}`);
      setIsOpen(false);
      return;
    }
    startNavigationProgress();
    router.push(`/search?q=${encodeURIComponent(trimmed)}`);
    setIsOpen(false);
  }

  function showAllResults() {
    const trimmed = query.trim();
    if (!trimmed) return;
    startNavigationProgress();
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
    <form className="relative w-full" role="search" onSubmit={submit} onBlur={handleBlur} onFocus={keepOpen}>
      <label className="sr-only" htmlFor={ids.input}>Kërko produkte</label>
      <div className="flex h-11 w-full overflow-hidden rounded-md border-2 border-brand-700 bg-surface focus-within:ring-3 focus-within:ring-brand-600/20">
        <input
          id={ids.input}
          className="min-w-0 flex-1 bg-transparent px-3.5 text-[15px] text-ink placeholder:text-muted focus:outline-none [&::-webkit-search-cancel-button]:hidden"
          type="search"
          autoComplete="off"
          placeholder="Kërko produkte, marka ose dyqane"
          value={query}
          onChange={(event) => updateQuery(event.target.value)}
          onFocus={() => {
            if (Array.from(query.trim()).length >= 2 && optionCount > 0) setIsOpen(true);
          }}
          onKeyDown={handleKeyDown}
          role="combobox"
          aria-autocomplete="list"
          aria-expanded={isOpen}
          aria-controls={isOpen ? ids.list : undefined}
          aria-activedescendant={activeDescendant}
        />
        <button
          className="grid w-12 shrink-0 place-items-center bg-brand-700 text-white hover:bg-brand-800 focus-visible:outline-offset-[-4px] focus-visible:outline-white"
          type="submit"
          aria-label="Shfaq rezultatet e kërkimit"
        >
          <Search className="size-5" aria-hidden="true" />
        </button>
      </div>
      {isOpen && (
        <div className="absolute inset-x-0 top-full z-50 mt-1.5 overflow-hidden rounded-lg border border-line bg-surface shadow-popover">
          <p className="border-b border-line px-4 py-2 text-[12px] font-semibold uppercase tracking-wide text-muted" aria-live="polite">
            {loading ? "Po kërkojmë…" : error ? "Produktet s’u ngarkuan." : optionCount ? "Sugjerime" : "Nuk gjetëm përputhje."}
          </p>
          <ul id={ids.list} role="listbox" aria-label="Sugjerime produktesh" className="max-h-[60vh] overflow-y-auto py-1">
            {relatedQueries.length > 0 && (
              <>
                <li className="px-4 pb-1 pt-2 text-[12px] font-medium text-muted" role="presentation">Kërkime të lidhura</li>
                {relatedQueries.map((relatedQuery, index) => {
                  const optionIndex = index;
                  return (
                    <li key={relatedQuery}>
                      <Link
                        id={ids.query(optionIndex)}
                        className="flex items-center gap-3 px-4 py-2 text-[14px] text-ink hover:bg-canvas aria-selected:bg-brand-50"
                        href={`/search?q=${encodeURIComponent(relatedQuery)}`}
                        role="option"
                        aria-selected={activeIndex === optionIndex}
                        onClick={() => setIsOpen(false)}
                      >
                        <Search className="size-4 text-muted" aria-hidden="true" />
                        <span className="flex-1 font-medium">{relatedQuery}</span>
                        <ArrowUpLeft className="size-4 text-muted" aria-hidden="true" />
                      </Link>
                    </li>
                  );
                })}
              </>
            )}
            {suggestions.length > 0 && relatedQueries.length > 0 && (
              <li className="px-4 pb-1 pt-3 text-[12px] font-medium text-muted" role="presentation">Produkte që përputhen</li>
            )}
            {suggestions.map((product, index) => {
              const optionIndex = relatedQueries.length + index;
              return (
                <li key={product.id}>
                  <Link
                    id={ids.product(index)}
                    className="flex items-center gap-3 px-4 py-2 hover:bg-canvas aria-selected:bg-brand-50"
                    href={`/products/${encodeURIComponent(product.id)}`}
                    role="option"
                    aria-selected={activeIndex === optionIndex}
                    onClick={() => setIsOpen(false)}
                  >
                    <span className="relative size-11 shrink-0 overflow-hidden rounded-md border border-line bg-white" aria-hidden="true">
                      <ProductArtwork product={product} />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-[14px] font-medium text-ink">{product.name}</span>
                      <span className="block truncate text-[12.5px] text-muted">{product.category} · {product.merchantName}</span>
                    </span>
                    <span className="tabular shrink-0 text-[14px] font-bold text-ink">{formatPrice(product.priceMinor, product.currency)}</span>
                  </Link>
                </li>
              );
            })}
          </ul>
          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-line bg-canvas px-4 py-2.5">
            <button className="flex items-center gap-1 text-[13.5px] font-semibold text-brand-700 hover:underline" type="button" onClick={showAllResults}>
              Shfaq të gjitha rezultatet <ArrowRight className="size-4" aria-hidden="true" />
            </button>
            {error && (
              <button
                className="text-[13px] font-medium text-ink-soft underline"
                type="button"
                onClick={() => setRetry((current) => current + 1)}
              >
                Provo sugjerimet përsëri
              </button>
            )}
          </div>
        </div>
      )}
    </form>
  );
}
