"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import Link from "next/link";
import { Check, ChevronLeft, ChevronRight, SearchX, SlidersHorizontal, X } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Alert, EmptyState, Input, NativeSelect, Skeleton } from "@/components/ui/primitives";
import { Sheet } from "@/components/ui/sheet";
import { cn } from "@/lib/cn";
import { isSearchPageResponse, isSearchResponse, type SearchResponse } from "./search-types";
import ProductCard from "./product-card";
import { formatPrice } from "./format-price";
import { categoryHref, categoryOptionsFromFacets, categorySegments } from "./category-tree";
import MerchantAvatar from "./merchant-avatar";
import type { MerchantProfile } from "./merchant-directory";
import styles from "./search-results.module.css";

const pageSize = 24;
const allowedSorts = ["relevance", "newest", "price-asc", "price-desc", "name-asc", "discount"] as const;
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
  onSale: boolean;
  sort: SortOrder;
  offset: number;
};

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
  if (filters.onSale) parameters.set("onSale", "1");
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
  const [brandsExpanded, setBrandsExpanded] = useState(false);
  const pagePath = storefront ? `/merchants/${encodeURIComponent(storefront.id)}` : "/search";

  // A plain category view has a cacheable path URL (/c/...); any refinement
  // (query, brand, seller, price, sort, page) is a /search URL.
  function browserUrl(next: SearchFilters, cursor = "") {
    const plainCategory = !storefront && !initialQuery && next.category && !next.brandName && !next.merchantId &&
      !next.merchantType && !next.currency && !next.minPrice && !next.maxPrice && !next.onSale &&
      next.sort === "relevance" && next.offset === 0;
    const categoryUrl = plainCategory ? categoryHref(next.category) : "";
    if (categoryUrl.startsWith("/c/")) return categoryUrl;
    // All offers, biggest discount first, has its own page.
    const plainOffers = !storefront && !initialQuery && next.onSale && !next.category && !next.brandName &&
      !next.merchantId && !next.merchantType && !next.currency && !next.minPrice && !next.maxPrice &&
      next.sort === "discount" && next.offset === 0;
    if (plainOffers) return "/oferta";
    const search = buildParameters(initialQuery, next, cursor).toString();
    return search ? `${pagePath}?${search}` : pagePath;
  }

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
    window.history.replaceState(null, "", browserUrl(next));
  }

  useEffect(() => {
    // The server already rendered the initial filters; identity (not a "first run"
    // flag) keeps this correct when effects run twice in development.
    if (filters === initialFilters && retry === 0) return;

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
  }, [filters, initialFilters, initialQuery, retry]);

  // Search sorts and filters prices within one currency. When every result
  // shares a currency (the usual case: all EUR), use it implicitly rather
  // than making the shopper pick it first.
  function soleCurrency() {
    const currencies = result?.facets?.currencies ?? [];
    return currencies.length === 1 ? currencies[0].value : "";
  }

  function applyPriceRange(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const minPrice = majorToMinor(minPriceDraft);
    const maxPrice = majorToMinor(maxPriceDraft);
    if (minPrice === null || maxPrice === null) {
      setFilterError("Shkruaj një çmim të vlefshëm, zero ose më të madh.");
      return;
    }
    const currency = filters.currency || soleCurrency();
    if (!currency && (minPrice || maxPrice)) {
      setFilterError("Zgjidh monedhën përpara se të filtrosh sipas çmimit.");
      return;
    }
    if (minPrice && maxPrice && Number(minPrice) > Number(maxPrice)) {
      setFilterError("Çmimi minimal nuk mund të jetë më i lartë se çmimi maksimal.");
      return;
    }
    updateFilters({ minPrice, maxPrice, ...(filters.currency || !(minPrice || maxPrice) ? {} : { currency }) });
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
      onSale: false,
      sort: "relevance",
      offset: 0,
    });
  }

  const facets = result?.facets;
  const offerCount = facets?.onSale ?? 0;
  // The range only means something within one currency (in practice, EUR).
  const priceCurrency = filters.currency || soleCurrency();
  const priceHint = priceCurrency && facets?.priceRange && facets.priceRange.maxMinor > 0 ? facets.priceRange : null;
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
    filters.onSale ||
    filters.sort !== "relevance",
  );

  const currentPage = Math.floor(filters.offset / pageSize) + 1;
  const pageCount = Math.max(1, Math.ceil(total / pageSize));
  const pageNumbers = Array.from(new Set([1, currentPage - 1, currentPage, currentPage + 1, pageCount]))
    .filter((page) => page >= 1 && page <= pageCount)
    .sort((left, right) => left - right);
  const categoryTrail = categorySegments(filters.category);
  const heading = storefront
    ? storefront.storeName
    : initialQuery
      ? <>Rezultatet për “{initialQuery}”</>
      : categoryTrail.at(-1) ?? (filters.onSale ? "Oferta" : "Të gjitha produktet");
  const activeFilterCount = [
    filters.category, filters.brandName, !storefront && filters.merchantId, filters.merchantType,
    filters.currency, filters.minPrice || filters.maxPrice, filters.onSale,
  ].filter(Boolean).length;

  function goToPage(page: number) {
    nextCursor.current = "";
    updateFilters({ offset: (page - 1) * pageSize });
    window.scrollTo({ top: 0, behavior: "smooth" });
  }

  const optionClass = (selected: boolean) => cn(
    styles.option,
    selected ? styles.optionSelected : styles.optionIdle,
  );
  const legendClass = styles.legend;

  function renderFilters(idPrefix: string) {
    const visibleBrands = brandsExpanded ? brandOptions : brandOptions.slice(0, 8);
    return (
      <div className={styles.filters}>
        <fieldset>
          <legend className={legendClass}>Kategoria</legend>
          <ul className={styles.categoryOptions}>
            <li>
              <button type="button" className={optionClass(!filters.category)} aria-pressed={!filters.category} onClick={() => updateFilters({ category: "" })}>
                Të gjitha kategoritë
              </button>
            </li>
            {categoryOptions.filter((option) =>
              // Categories with no results are dead ends; the selected one stays
              // (with its parents) so it can still be seen and cleared.
              (option.count > 0 ||
                filters.category === option.path ||
                filters.category.startsWith(`${option.path} > `)) &&
              (option.depth === 0 ||
                filters.category === option.parentPath ||
                filters.category.startsWith(`${option.parentPath} > `))).map((option) => (
              <li key={option.path} style={{ paddingLeft: `${option.depth * 12}px` }}>
                <button
                  type="button"
                  className={optionClass(filters.category === option.path)}
                  aria-pressed={filters.category === option.path}
                  onClick={() => updateFilters({ category: option.path })}
                >
                  <span className={styles.optionLabel}>{option.name}</span>
                  <span className={styles.optionCount}>{option.count}</span>
                </button>
              </li>
            ))}
          </ul>
        </fieldset>

        {(facets?.currencies.length ?? 0) > 1 || filters.currency ? (
          <div className={styles.filterGroup}>
            <label className={cn(legendClass, styles.block)} htmlFor={`${idPrefix}-currency`}>Monedha</label>
            <NativeSelect
              id={`${idPrefix}-currency`}
              className={styles.compactSelect}
              value={filters.currency}
              onChange={(event) => updateFilters({ currency: event.target.value })}
            >
              <option value="">Të gjitha monedhat</option>
              {facets?.currencies.map((facet) => (
                <option value={facet.value} key={facet.value}>{facet.value} ({facet.count})</option>
              ))}
            </NativeSelect>
          </div>
        ) : null}

        <form className={styles.filterGroup} onSubmit={applyPriceRange} noValidate>
          <fieldset>
            <legend className={cn(legendClass, styles.legendRow)}>
              Çmimi {filters.currency || soleCurrency() ? `(${filters.currency || soleCurrency()})` : ""}
            </legend>
            <div className={styles.priceRange}>
              <label className={styles.priceInput}>
                <span className="sr-only">Çmimi minimal</span>
                <Input
                  id={`${idPrefix}-min-price`}
                  className={styles.compactSelect}
                  type="number"
                  min="0"
                  step="0.01"
                  inputMode="decimal"
                  placeholder="Nga"
                  value={minPriceDraft}
                  onChange={(event) => setMinPriceDraft(event.target.value)}
                />
              </label>
              <span className={styles.dash} aria-hidden="true">–</span>
              <label className={styles.priceInput}>
                <span className="sr-only">Çmimi maksimal</span>
                <Input
                  id={`${idPrefix}-max-price`}
                  className={styles.compactSelect}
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
            {priceHint && (
              <p className={styles.priceHint}>
                Çmimet këtu: {formatPrice(priceHint.minMinor, priceCurrency)} – {formatPrice(priceHint.maxMinor, priceCurrency)}
              </p>
            )}
            <Button type="submit" variant="secondary" size="sm" block className={styles.applyPrice}>Apliko çmimin</Button>
          </fieldset>
          {filterError && <p className={styles.filterError} role="alert">{filterError}</p>}
        </form>

        {(offerCount > 0 || filters.onSale) && (
          <fieldset className={styles.filterGroup}>
            <legend className={legendClass}>Oferta</legend>
            <button
              type="button"
              className={optionClass(filters.onSale)}
              aria-pressed={filters.onSale}
              onClick={() => updateFilters({ onSale: !filters.onSale })}
            >
              <span className={styles.optionLabel}>Vetëm produktet në ofertë</span>
              <span className={styles.optionCount}>{offerCount}</span>
            </button>
          </fieldset>
        )}

        {brandOptions.length > 0 && (
          <fieldset className={styles.filterGroup}>
            <legend className={cn(legendClass, styles.legendRow)}>Marka</legend>
            <ul className={styles.optionList}>
              {visibleBrands.map((facet) => {
                const selected = filters.brandName === facet.value;
                return (
                  <li key={facet.value}>
                    <button type="button" className={optionClass(selected)} aria-pressed={selected} onClick={() => updateFilters({ brandName: selected ? "" : facet.value })}>
                      <span className={styles.checkLabel}>
                        <span className={cn(styles.checkbox, selected ? styles.checkboxOn : styles.checkboxOff)} aria-hidden="true">
                          {selected && <Check className={styles.checkIcon} strokeWidth={3} />}
                        </span>
                        <span className={styles.truncate}>{facet.value}</span>
                      </span>
                      <span className={styles.optionCount}>{facet.count}</span>
                    </button>
                  </li>
                );
              })}
            </ul>
            {brandOptions.length > 8 && (
              <button type="button" className={styles.showMore} onClick={() => setBrandsExpanded((value) => !value)}>
                {brandsExpanded ? "Shfaq më pak" : `Shfaq të gjitha (${brandOptions.length})`}
              </button>
            )}
          </fieldset>
        )}

        {!storefront && (facets?.merchants.length ?? 0) > 0 && (
          <fieldset className={styles.filterGroup}>
            <legend className={cn(legendClass, styles.legendRow)}>Dyqani</legend>
            <ul className={styles.optionList}>
              {facets?.merchants.map((merchant) => {
                const selected = filters.merchantId === merchant.id;
                return (
                  <li key={merchant.id}>
                    <button type="button" className={optionClass(selected)} aria-pressed={selected} onClick={() => updateFilters({ merchantId: selected ? "" : merchant.id })}>
                      <span className={styles.truncate}>{merchant.name}</span>
                      <span className={styles.optionCount}>{merchant.count}</span>
                    </button>
                  </li>
                );
              })}
            </ul>
          </fieldset>
        )}

        {!storefront && (
          <fieldset className={styles.filterGroup}>
            <legend className={cn(legendClass, styles.legendRow)}>Shitësi</legend>
            <div className={styles.segmented}>
              {[
                { value: "", label: "Të gjithë" },
                { value: "OWN", label: "Pantreg" },
                { value: "PARTNER", label: "Partnerët" },
              ].map((option) => (
                <button
                  type="button"
                  key={option.value || "all"}
                  aria-pressed={filters.merchantType === option.value}
                  className={cn(styles.segment, filters.merchantType === option.value ? styles.segmentOn : styles.segmentOff)}
                  onClick={() => updateFilters({ merchantType: option.value as MerchantType })}
                >
                  {option.label}
                </button>
              ))}
            </div>
          </fieldset>
        )}

        {hasActiveFilterState && (
          <div className={styles.filterFooter}>
            <Button variant="ghost" size="sm" onClick={clearFilters}>Pastro të gjitha filtrat</Button>
          </div>
        )}
      </div>
    );
  }

  return (
    <main className={`${styles.page} container-page`}>
      <nav aria-label="Gjurma e navigimit" className={styles.breadcrumbs}>
        <ol className={styles.crumbs}>
          <li><Link href="/" className={styles.crumbLink}>Kryefaqja</Link></li>
          <li aria-hidden="true"><ChevronRight className={styles.crumbIcon} /></li>
          {storefront ? (
            <li><Link href="/merchants" className={styles.crumbLink}>Dyqanet</Link></li>
          ) : (
            <>
              <li><Link href="/search" className={styles.crumbLink}>Produktet</Link></li>
              {categoryTrail.map((segment, index) => (
                <li key={`${segment}-${index}`} className={styles.crumb}>
                  <ChevronRight className={styles.crumbIcon} aria-hidden="true" />
                  <Link href={categoryHref(categoryTrail.slice(0, index + 1).join(" > "))} className={styles.crumbLink}>{segment}</Link>
                </li>
              ))}
            </>
          )}
        </ol>
      </nav>

      <header className={styles.storeHeader}>
        {storefront && (
          <span className={styles.storeAvatar}>
            <MerchantAvatar name={storefront.storeName} imageUrl={storefront.profileImageUrl} decorative />
          </span>
        )}
        <div className={styles.headingText}>
          <h1 className={styles.title}>{heading}</h1>
          <p className={styles.subtitle} aria-live="polite">
            {storefront ? "Dyqan partner i verifikuar · " : ""}
            {loading ? "Po përditësohen rezultatet…" : `${total.toLocaleString("sq")} ${total === 1 ? "produkt" : "produkte"}`}
          </p>
          {!loading && total > 0 && (result?.correctedQuery || result?.relaxed) && (
            <p className={styles.queryNotice} role="status">
              {result.correctedQuery
                ? <>Shfaqen rezultatet për <strong>„{result.correctedQuery}“</strong>, sepse për „{result.query}“ nuk kishte përputhje.</>
                : <>Asnjë produkt nuk përputhet saktësisht me „{result.query}“. Këto janë më të afërtat.</>}
            </p>
          )}
        </div>
      </header>

      <div className={styles.layout}>
        <aside className={styles.sidebar} aria-label="Filtro rezultatet">
          <div className={styles.sidebarPanel}>
            {renderFilters("desktop")}
          </div>
        </aside>

        <section aria-labelledby="search-results-title" aria-busy={loading} className={styles.headingText}>
          {/* Product titles are h3: this keeps the outline h1 > h2 > h3. */}
          <h2 id="search-results-title" className="sr-only">Produktet e gjetura</h2>
          <div className={styles.toolbar}>
            <div className={styles.toolbarStart}>
              <Sheet
                open={mobileFiltersOpen}
                onOpenChange={setMobileFiltersOpen}
                side="bottom"
                title="Filtrat"
                description={`${total} ${total === 1 ? "produkt" : "produkte"}`}
                trigger={
                  <Button variant="secondary" className={styles.filtersButton}>
                    <SlidersHorizontal aria-hidden="true" />
                    Filtrat
                    {activeFilterCount > 0 && (
                      <span className={styles.filterCount}>{activeFilterCount}</span>
                    )}
                  </Button>
                }
                footer={
                  <Button variant="primary" block size="lg" onClick={() => setMobileFiltersOpen(false)}>
                    Shfaq {total} {total === 1 ? "produkt" : "produkte"}
                  </Button>
                }
              >
                <div className={styles.sheetBody}>{renderFilters("mobile")}</div>
              </Sheet>
              <p className={styles.resultCount}>
                {total === 0 ? "Asnjë rezultat" : `Shfaqen ${start}–${end} nga ${total}`}
              </p>
            </div>
            <label className={styles.sortLabel} htmlFor="search-sort">
              <span className={styles.sortText}>Rendit sipas</span>
              <span className={`${styles.sortTextShort} sr-only`}>Rendit sipas</span>
              <NativeSelect
                id="search-sort"
                className={styles.sortSelect}
                value={filters.sort}
                onChange={(event) => {
                  const sort = event.target.value as SortOrder;
                  const byPrice = sort === "price-asc" || sort === "price-desc";
                  updateFilters({ sort, ...(byPrice && !filters.currency && soleCurrency() ? { currency: soleCurrency() } : {}) });
                }}
              >
                <option value="relevance">Më të përshtatshmet</option>
                <option value="newest">Më të rejat</option>
                <option value="price-asc" disabled={!filters.currency && !soleCurrency()}>Çmimi: më i ulëti</option>
                <option value="price-desc" disabled={!filters.currency && !soleCurrency()}>Çmimi: më i larti</option>
                <option value="name-asc">Emri: A–Z</option>
                {(offerCount > 0 || filters.sort === "discount") && <option value="discount">Zbritja më e madhe</option>}
              </NativeSelect>
            </label>
          </div>

          {hasActiveFilterState && (
            <div className={styles.chips} aria-label="Filtrat aktivë">
              {filters.category && <FilterChip key="category" label={categorySegments(filters.category).at(-1) ?? filters.category} onRemove={() => updateFilters({ category: "" })} />}
              {filters.brandName && <FilterChip key="brand" label={filters.brandName} onRemove={() => updateFilters({ brandName: "" })} />}
              {!storefront && filters.merchantId && <FilterChip key="merchant" label={facets?.merchants.find((merchant) => merchant.id === filters.merchantId)?.name ?? "Dyqani i zgjedhur"} onRemove={() => updateFilters({ merchantId: "" })} />}
              {filters.merchantType && <FilterChip key="merchantType" label={filters.merchantType === "OWN" ? "Pantreg" : "Partnerët"} onRemove={() => updateFilters({ merchantType: "" })} />}
              {filters.onSale && <FilterChip key="onSale" label="Në ofertë" onRemove={() => updateFilters({ onSale: false })} />}
              {filters.currency && <FilterChip key="currency" label={filters.currency} onRemove={() => updateFilters({ currency: "" })} />}
              {(filters.minPrice || filters.maxPrice) && <FilterChip key="price" label={["Çmimi", filters.minPrice && `nga ${minorToMajor(filters.minPrice)}`, filters.maxPrice && `deri ${minorToMajor(filters.maxPrice)}`].filter(Boolean).join(" ")} onRemove={() => {
                  setMinPriceDraft("");
                  setMaxPriceDraft("");
                  updateFilters({ minPrice: "", maxPrice: "" });
                }} />}
              {filters.sort !== "relevance" && <FilterChip key="sort" label={filters.sort === "newest" ? "Më të rejat" : filters.sort === "name-asc" ? "Emri: A–Z" : filters.sort === "discount" ? "Zbritja më e madhe" : filters.sort === "price-asc" ? "Çmimi në rritje" : "Çmimi në zbritje"} onRemove={() => updateFilters({ sort: "relevance" })} />}
              <button type="button" className={styles.clearAll} onClick={clearFilters}>Pastro të gjitha</button>
            </div>
          )}

          {error ? (
            <Alert tone="danger" role="alert" className={styles.alertRow}>
              <span><strong className={styles.block}>Kërkimi nuk u ngarkua</strong>Kontrollo lidhjen dhe provo përsëri.</span>
              <Button variant="secondary" size="sm" onClick={() => setRetry((value) => value + 1)}>Provo përsëri</Button>
            </Alert>
          ) : result?.items.length ? (
            <div className={cn(styles.results, loading && styles.resultsLoading)}>
              {result.items.map((product, index) => (
                <ProductCard key={product.id} product={product} eager={index < 4} />
              ))}
            </div>
          ) : loading ? (
            <div className={styles.skeletonGrid} aria-hidden="true">
              {Array.from({ length: 8 }, (_, index) => (
                <div key={index} className={styles.skeletonCard}>
                  <Skeleton className={styles.skeletonImage} />
                  <Skeleton className={styles.skeletonName} />
                  <Skeleton className={styles.skeletonPrice} />
                </div>
              ))}
            </div>
          ) : (
            <div className={styles.emptyBox}>
              <EmptyState
                icon={<SearchX aria-hidden="true" />}
                title="Nuk gjetëm produkte"
                description="Provo një fjalë tjetër, kontrollo drejtshkrimin ose hiq disa filtra."
                action={
                  <>
                    {hasActiveFilterState && <Button variant="primary" onClick={clearFilters}>Pastro filtrat</Button>}
                    <Link href="/search" className={styles.browseAll}>Shfleto të gjitha produktet</Link>
                  </>
                }
              />
            </div>
          )}

          {(hasPrevious || hasNext) && (
            <nav className={styles.pagination} aria-label="Faqet e rezultateve">
              <Button variant="secondary" disabled={!hasPrevious || loading} onClick={() => goToPage(currentPage - 1)}>
                <ChevronLeft aria-hidden="true" /> <span className={styles.wideOnly}>Më parë</span>
                <span className={`${styles.sortTextShort} sr-only`}>Faqja e mëparshme</span>
              </Button>
              {pageNumbers.map((page, index) => (
                <span key={page} className={styles.pageGroup}>
                  {index > 0 && page - pageNumbers[index - 1] > 1 && <span className={styles.ellipsis} aria-hidden="true">…</span>}
                  <button
                    type="button"
                    className={cn(
                      styles.pageButton,
                      page === currentPage ? styles.pageCurrent : styles.pageOther,
                    )}
                    aria-current={page === currentPage ? "page" : undefined}
                    aria-label={`Faqja ${page}`}
                    disabled={loading}
                    onClick={() => page !== currentPage && goToPage(page)}
                  >
                    {page}
                  </button>
                </span>
              ))}
              <Button
                variant="secondary"
                disabled={!hasNext || loading}
                onClick={() => {
                  const next = { ...filters, offset: filters.offset + pageSize };
                  setFilters(next);
                  window.history.replaceState(null, "", browserUrl(next, nextCursor.current));
                  window.scrollTo({ top: 0, behavior: "smooth" });
                }}
              >
                <span className={styles.wideOnly}>Më pas</span>
                <span className={`${styles.sortTextShort} sr-only`}>Faqja tjetër</span>
                <ChevronRight aria-hidden="true" />
              </Button>
            </nav>
          )}
        </section>
      </div>
    </main>
  );
}

function FilterChip({ label, onRemove }: { label: string; onRemove: () => void }) {
  return (
    <button
      type="button"
      onClick={onRemove}
      className={styles.chip}
      aria-label={`Hiq filtrin: ${label}`}
    >
      <span className={styles.truncate}>{label}</span>
      <X className={styles.chipIcon} aria-hidden="true" />
    </button>
  );
}
