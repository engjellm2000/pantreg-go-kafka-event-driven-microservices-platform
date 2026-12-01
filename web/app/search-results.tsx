"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import Link from "next/link";
import CartButton from "./cart-button";
import ProductArtwork from "./product-artwork";
import { isSearchPageResponse, isSearchResponse, type SearchResponse } from "./search-types";
import FavoriteButton from "./favorite-button";
import ProductIdentity from "./product-identity";
import ProductPrice from "./product-price";
import { categoryOptionsFromFacets } from "./category-tree";
import MerchantAvatar from "./merchant-avatar";
import type { MerchantProfile } from "./merchant-directory";

const pageSize = 24;
const allowedSorts = ["relevance", "newest", "price-asc", "price-desc", "name-asc"] as const;
type SortOrder = (typeof allowedSorts)[number];
type MerchantType = "" | "OWN" | "PARTNER";

type SearchFilters = {
  category: string;
  brandName: string;
  merchantId: string;
  merchantType: MerchantType;
  currency: string;
  minPrice: string;
  maxPrice: string;
  sort: SortOrder;
  offset: number;
};

const directionContract = `<!--
THESIS: Search earns trust by making a broad marketplace easy to narrow; it refuses a client-filtered slice of the catalog.
OWN-WORLD: ShopClass mineral greens, pine ink, muted clay, worn brass, and tactile catalog edges remain the visual language.
STORY: Shoppers refine one real, ranked result set by category, seller, currency, and price, then compare and add products.
FIRST VIEWPORT: A clear query heading and result count lead into a compact filter rail and a three-column product grid; sorting stays above the results.
FORM: Search-results extension of the established ShopClass marketplace, using the existing catalog products, cards, and interaction language.
-->`;

function minorToMajor(value: string) {
  if (!value.trim()) return "";
  const parsed = Number(value);
  return Number.isFinite(parsed) ? String(parsed / 100) : "";
}

function majorToMinor(value: string): string | null {
  if (!value.trim()) return "";
  const parsed = Number(value);
  if (!Number.isFinite(parsed) || parsed < 0) return null;
  return String(Math.round(parsed * 100));
}

function buildParameters(query: string, filters: SearchFilters, cursor = "") {
  const parameters = new URLSearchParams({
    q: query,
    sort: filters.sort,
    limit: String(pageSize),
    offset: String(filters.offset),
  });
  if (cursor) {
    parameters.set("cursor", cursor);
    parameters.set("includeMetadata", "false");
  }
  if (filters.category) parameters.set("category", filters.category);
  if (filters.brandName) parameters.set("brand", filters.brandName);
  if (filters.merchantId) parameters.set("merchantId", filters.merchantId);
  if (filters.merchantType) parameters.set("merchantType", filters.merchantType);
  if (filters.currency) parameters.set("currency", filters.currency);
  if (filters.minPrice) parameters.set("minPrice", filters.minPrice);
  if (filters.maxPrice) parameters.set("maxPrice", filters.maxPrice);
  return parameters;
}

export default function SearchResults({
  initialQuery,
  initialFilters,
  initialResult,
  initialError,
  initialCursor = "",
  storefront,
}: {
  initialQuery: string;
  initialFilters: SearchFilters;
  initialResult: SearchResponse | null;
  initialError: boolean;
  initialCursor?: string;
  storefront?: MerchantProfile;
}) {
  const [filters, setFilters] = useState(initialFilters);
  const nextCursor = useRef(initialCursor);
  const [minPriceDraft, setMinPriceDraft] = useState(minorToMajor(initialFilters.minPrice));
  const [maxPriceDraft, setMaxPriceDraft] = useState(minorToMajor(initialFilters.maxPrice));
  const [result, setResult] = useState(initialResult);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(initialError);
  const [filterError, setFilterError] = useState("");
  const [retry, setRetry] = useState(0);
  const [mobileFiltersOpen, setMobileFiltersOpen] = useState(false);
  const firstRequest = useRef(true);
  const pagePath = storefront ? `/merchants/${encodeURIComponent(storefront.id)}` : "/search";

  function updateFilters(patch: Partial<SearchFilters>) {
    const next = { ...filters, ...patch, offset: patch.offset ?? 0 };
    nextCursor.current = "";
    if (patch.currency === "") {
      next.minPrice = "";
      next.maxPrice = "";
      setMinPriceDraft("");
      setMaxPriceDraft("");
      if (next.sort === "price-asc" || next.sort === "price-desc") {
        next.sort = "relevance";
      }
    }
    setFilters(next);
    setFilterError("");
    const parameters = buildParameters(initialQuery, next);
    const search = parameters.toString();
    window.history.replaceState(null, "", search ? `${pagePath}?${search}` : pagePath);
  }

  useEffect(() => {
    if (firstRequest.current) {
      firstRequest.current = false;
      return;
    }

    const controller = new AbortController();
    const timer = window.setTimeout(async () => {
      setLoading(true);
      setError(false);
      try {
        const parameters = buildParameters(initialQuery, filters, nextCursor.current);
        const response = await fetch(`/api/search?${parameters.toString()}`, {
          signal: controller.signal,
        });
        if (!response.ok) throw new Error("Search request failed");
        const payload: unknown = await response.json();
        if (isSearchResponse(payload)) {
          setResult(payload);
        } else if (isSearchPageResponse(payload)) {
          setResult((current) => current ? { ...current, ...payload } : current);
        } else {
          throw new Error("Invalid search response");
        }
        nextCursor.current = response.headers.get("X-Next-Cursor") ?? "";
      } catch (requestError) {
        if (requestError instanceof Error && requestError.name === "AbortError") return;
        setError(true);
      } finally {
        if (!controller.signal.aborted) setLoading(false);
      }
    }, 120);

    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [filters, initialQuery, retry]);

  function applyPriceRange(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const minPrice = majorToMinor(minPriceDraft);
    const maxPrice = majorToMinor(maxPriceDraft);
    if (minPrice === null || maxPrice === null) {
      setFilterError("Shkruaj një çmim të vlefshëm, zero ose më të madh.");
      return;
    }
    if (!filters.currency && (minPrice || maxPrice)) {
      setFilterError("Zgjidh monedhën përpara se të filtrosh sipas çmimit.");
      return;
    }
    if (minPrice && maxPrice && Number(minPrice) > Number(maxPrice)) {
      setFilterError("Çmimi minimal nuk mund të jetë më i lartë se çmimi maksimal.");
      return;
    }
    updateFilters({ minPrice, maxPrice });
  }

  function clearFilters() {
    setMinPriceDraft("");
    setMaxPriceDraft("");
    updateFilters({
      category: "",
      brandName: "",
      merchantId: storefront?.id ?? "",
      merchantType: "",
      currency: "",
      minPrice: "",
      maxPrice: "",
      sort: "relevance",
      offset: 0,
    });
  }

  const facets = result?.facets;
  const categoryOptions = categoryOptionsFromFacets([
    ...(facets?.categories ?? []),
    ...(filters.category ? [{ value: filters.category, count: 0 }] : []),
  ]);
  const brandOptions = [
    ...(facets?.brands ?? []),
    ...(filters.brandName && !(facets?.brands ?? []).some((facet) => facet.value === filters.brandName)
      ? [{ value: filters.brandName, count: 0 }]
      : []),
  ];
  const total = result?.total ?? 0;
  const start = total === 0 ? 0 : filters.offset + 1;
  const end = Math.min(filters.offset + (result?.count ?? 0), total);
  const hasPrevious = filters.offset > 0;
  const hasNext = filters.offset + pageSize < total;
  const hasActiveFilterState = Boolean(
    filters.category ||
    filters.brandName ||
    (!storefront && filters.merchantId) ||
    filters.merchantType ||
    filters.currency ||
    filters.minPrice ||
    filters.maxPrice ||
    filters.sort !== "relevance",
  );

  return (
    <main className="search-page">
      <template dangerouslySetInnerHTML={{ __html: directionContract }} />
      <header className="search-page-heading">
        <div>
          {storefront ? (
            <div className="merchant-storefront-identity">
              <MerchantAvatar name={storefront.storeName} imageUrl={storefront.profileImageUrl} decorative />
              <div>
                <h1>{storefront.storeName}</h1>
                <p>Shfleto produktet e dyqanit në ShopClass.</p>
                <Link className="merchant-storefront-back" href="/merchants">Të gjithë shitësit</Link>
              </div>
            </div>
          ) : (
            <>
              <h1>{initialQuery ? <>Rezultatet për <span>“{initialQuery}”</span></> : "Kërko në ShopClass"}</h1>
              <p>
                {initialQuery
                  ? "Rendit dhe filtro ofertat e ShopClass dhe partnerëve."
                  : "Shfleto produktet ose shkruaj një emër, kategori apo shitës."}
              </p>
            </>
          )}
        </div>
        <p className="search-total" aria-live="polite">
          {loading ? "Po përditësohen rezultatet…" : `${total} ${total === 1 ? "produkt" : "produkte"}`}
        </p>
      </header>

      <div className="search-layout">
        <aside className="search-filter-panel" aria-label="Filtro rezultatet">
          <button
            className="search-filter-toggle"
            type="button"
            aria-expanded={mobileFiltersOpen}
            aria-controls="search-filter-content"
            onClick={() => setMobileFiltersOpen((open) => !open)}
          >
            Filtro rezultatet <span aria-hidden="true">{mobileFiltersOpen ? "−" : "+"}</span>
          </button>
          <div id="search-filter-content" className="search-filter-content" data-open={mobileFiltersOpen}>
            <label className="search-filter-field">
              <span>Kategoria</span>
              <select
                value={filters.category}
                onChange={(event) => updateFilters({ category: event.target.value })}
              >
                <option value="">Të gjitha kategoritë</option>
                {categoryOptions.map((option) => (
                  <option value={option.path} key={option.path}>
                    {`${"— ".repeat(option.depth)}${option.name} (${option.count})`}
                  </option>
                ))}
              </select>
            </label>

            <label className="search-filter-field">
              <span>Marka</span>
              <select
                value={filters.brandName}
                onChange={(event) => updateFilters({ brandName: event.target.value })}
              >
                <option value="">Të gjitha markat</option>
                {brandOptions.map((facet) => (
                  <option value={facet.value} key={facet.value}>
                    {facet.value} ({facet.count})
                  </option>
                ))}
              </select>
            </label>

            {!storefront && (
              <label className="search-filter-field">
                <span>Dyqani</span>
                <select
                  value={filters.merchantId}
                  onChange={(event) => updateFilters({ merchantId: event.target.value })}
                >
                  <option value="">Të gjithë shitësit</option>
                  {facets?.merchants.map((merchant) => (
                    <option value={merchant.id} key={merchant.id}>
                      {merchant.name} ({merchant.count})
                    </option>
                  ))}
                </select>
              </label>
            )}

            {!storefront && (
              <fieldset className="search-merchant-filter">
                <legend>Shitësi</legend>
                {[
                  { value: "", label: "Të gjithë" },
                  { value: "OWN", label: "ShopClass" },
                  { value: "PARTNER", label: "Partnerët" },
                ].map((option) => (
                  <button
                    type="button"
                    key={option.value || "all"}
                    aria-pressed={filters.merchantType === option.value}
                    onClick={() => updateFilters({ merchantType: option.value as MerchantType })}
                  >
                    {option.label}
                  </button>
                ))}
              </fieldset>
            )}

            <label className="search-filter-field">
              <span>Monedha</span>
              <select
                value={filters.currency}
                onChange={(event) => updateFilters({ currency: event.target.value })}
              >
                <option value="">Të gjitha monedhat</option>
                {facets?.currencies.map((facet) => (
                  <option value={facet.value} key={facet.value}>{facet.value} ({facet.count})</option>
                ))}
              </select>
            </label>

            <form className="search-price-filter" onSubmit={applyPriceRange}>
              <fieldset>
                <legend>Çmimi {filters.currency ? `(${filters.currency})` : ""}</legend>
                <div className="search-price-fields">
                  <label>
                    <span className="sr-only">Çmimi minimal</span>
                    <input
                      type="number"
                      min="0"
                      step="0.01"
                      inputMode="decimal"
                      placeholder="Nga"
                      value={minPriceDraft}
                      onChange={(event) => setMinPriceDraft(event.target.value)}
                    />
                  </label>
                  <label>
                    <span className="sr-only">Çmimi maksimal</span>
                    <input
                      type="number"
                      min="0"
                      step="0.01"
                      inputMode="decimal"
                      placeholder="Deri"
                      value={maxPriceDraft}
                      onChange={(event) => setMaxPriceDraft(event.target.value)}
                    />
                  </label>
                </div>
                <button className="search-filter-apply" type="submit">Apliko çmimin</button>
              </fieldset>
            </form>

            {filterError && <p className="search-filter-error" role="alert">{filterError}</p>}
            <button className="search-clear-filters" type="button" onClick={clearFilters}>
              Pastro filtrat
            </button>
          </div>
        </aside>

        <section className="search-results" aria-label="Produktet e gjetura" aria-busy={loading}>
          {hasActiveFilterState && (
            <div className="search-active-filters" aria-label="Filtrat aktivë">
              {filters.category && (
                <button type="button" onClick={() => updateFilters({ category: "" })}>
                  <span>{filters.category}</span><b aria-hidden="true">×</b>
                </button>
              )}
              {filters.brandName && (
                <button type="button" onClick={() => updateFilters({ brandName: "" })}>
                  <span>{filters.brandName}</span><b aria-hidden="true">×</b>
                </button>
              )}
              {!storefront && filters.merchantId && (
                <button type="button" onClick={() => updateFilters({ merchantId: "" })}>
                  <span>Dyqani i zgjedhur</span><b aria-hidden="true">×</b>
                </button>
              )}
              {filters.merchantType && (
                <button type="button" onClick={() => updateFilters({ merchantType: "" })}>
                  <span>{filters.merchantType === "OWN" ? "ShopClass" : "Partnerët"}</span><b aria-hidden="true">×</b>
                </button>
              )}
              {filters.currency && (
                <button type="button" onClick={() => updateFilters({ currency: "" })}>
                  <span>{filters.currency}</span><b aria-hidden="true">×</b>
                </button>
              )}
              {(filters.minPrice || filters.maxPrice) && (
                <button
                  type="button"
                  onClick={() => {
                    setMinPriceDraft("");
                    setMaxPriceDraft("");
                    updateFilters({ minPrice: "", maxPrice: "" });
                  }}
                >
                  <span>Çmimi i filtruar</span><b aria-hidden="true">×</b>
                </button>
              )}
              {filters.sort !== "relevance" && (
                <button type="button" onClick={() => updateFilters({ sort: "relevance" })}>
                  <span>
                    {filters.sort === "newest"
                      ? "Më të rejat"
                      : filters.sort === "name-asc"
                        ? "Emri: A–Z"
                        : "Çmimi i renditur"}
                  </span>
                  <b aria-hidden="true">×</b>
                </button>
              )}
            </div>
          )}
          <div className="search-results-toolbar">
            <p>
              {total === 0 ? "Asnjë rezultat" : `Shfaqen ${start}–${end} nga ${total}`}
            </p>
            <label>
              <span>Rendit sipas</span>
              <select
                value={filters.sort}
                onChange={(event) => updateFilters({ sort: event.target.value as SortOrder })}
              >
                <option value="relevance">Përputhja më e mirë</option>
                <option value="newest">Më të rejat</option>
                <option value="price-asc" disabled={!filters.currency}>Çmimi: nga i ulëti</option>
                <option value="price-desc" disabled={!filters.currency}>Çmimi: nga i larti</option>
                <option value="name-asc">Emri: A–Z</option>
              </select>
            </label>
          </div>

          {error ? (
            <div className="search-message" role="alert">
              <h2>Kërkimi nuk u ngarkua</h2>
              <p>Kontrollo lidhjen dhe provo përsëri.</p>
              <button className="outline-button" type="button" onClick={() => setRetry((value) => value + 1)}>
                Provo përsëri
              </button>
            </div>
          ) : result?.items.length ? (
            <div className="grid">
              {result.items.map((product) => {
                return (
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
                    <h2><Link href={`/products/${encodeURIComponent(product.id)}`}>{product.name}</Link></h2>
                    <ProductIdentity product={product} compact />
                    <div className="buy">
                      <ProductPrice product={product} />
                      <div className="favorite-cart-actions">
                        <FavoriteButton product={product} compact />
                        <CartButton product={product} compact />
                      </div>
                    </div>
                  </article>
                );
              })}
            </div>
          ) : !error ? (
            <div className="search-message">
              <h2>Nuk gjetëm produkte</h2>
              <p>Provo një fjalë tjetër ose hiq disa filtra.</p>
              <button className="text-button" type="button" onClick={clearFilters}>
                Pastro filtrat
              </button>
            </div>
          ) : null}

          {(hasPrevious || hasNext) && (
            <nav className="search-pagination" aria-label="Faqet e rezultateve">
              <button
                className="outline-button"
                type="button"
                disabled={!hasPrevious || loading}
                onClick={() => {
                  nextCursor.current = "";
                  updateFilters({ offset: Math.max(0, filters.offset - pageSize) });
                }}
              >
                ← Më parë
              </button>
              <span>{start}–{end} nga {total}</span>
              <button
                className="outline-button"
                type="button"
                disabled={!hasNext || loading}
                onClick={() => {
                  const next = { ...filters, offset: filters.offset + pageSize };
                  setFilters(next);
                  const parameters = buildParameters(initialQuery, next, nextCursor.current);
                  const search = parameters.toString();
                  window.history.replaceState(null, "", search ? `${pagePath}?${search}` : pagePath);
                }}
              >
                Më shumë →
              </button>
            </nav>
          )}
        </section>
      </div>
    </main>
  );
}
