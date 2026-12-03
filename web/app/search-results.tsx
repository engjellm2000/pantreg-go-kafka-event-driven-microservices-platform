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
import { categoryHref, categoryOptionsFromFacets, categorySegments } from "./category-tree";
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
  const [brandsExpanded, setBrandsExpanded] = useState(false);
  const pagePath = storefront ? `/merchants/${encodeURIComponent(storefront.id)}` : "/search";

  // A plain category view has a cacheable path URL (/c/...); any refinement
  // (query, brand, seller, price, sort, page) is a /search URL.
  function browserUrl(next: SearchFilters, cursor = "") {
    const plainCategory = !storefront && !initialQuery && next.category && !next.brandName && !next.merchantId &&
      !next.merchantType && !next.currency && !next.minPrice && !next.maxPrice &&
      next.sort === "relevance" && next.offset === 0;
    const categoryUrl = plainCategory ? categoryHref(next.category) : "";
    if (categoryUrl.startsWith("/c/")) return categoryUrl;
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
      : categoryTrail.at(-1) ?? "Të gjitha produktet";
  const activeFilterCount = [
    filters.category, filters.brandName, !storefront && filters.merchantId, filters.merchantType,
    filters.currency, filters.minPrice || filters.maxPrice,
  ].filter(Boolean).length;

  function goToPage(page: number) {
    nextCursor.current = "";
    updateFilters({ offset: (page - 1) * pageSize });
    window.scrollTo({ top: 0, behavior: "smooth" });
  }

  const optionClass = (selected: boolean) => cn(
    "flex w-full items-center justify-between gap-2 rounded-md px-2.5 py-1.5 text-left text-[13.5px] transition-colors",
    selected ? "bg-brand-50 font-semibold text-brand-800" : "text-ink-soft hover:bg-canvas hover:text-ink",
  );
  const legendClass = "mb-2 text-[12.5px] font-bold uppercase tracking-wide text-ink";

  function renderFilters(idPrefix: string) {
    const visibleBrands = brandsExpanded ? brandOptions : brandOptions.slice(0, 8);
    return (
      <div className="space-y-5">
        <fieldset>
          <legend className={legendClass}>Kategoria</legend>
          <ul className="space-y-0.5">
            <li>
              <button type="button" className={optionClass(!filters.category)} aria-pressed={!filters.category} onClick={() => updateFilters({ category: "" })}>
                Të gjitha kategoritë
              </button>
            </li>
            {categoryOptions.filter((option) =>
              option.depth === 0 ||
              filters.category === option.parentPath ||
              filters.category.startsWith(`${option.parentPath} > `)).map((option) => (
              <li key={option.path} style={{ paddingLeft: `${option.depth * 12}px` }}>
                <button
                  type="button"
                  className={optionClass(filters.category === option.path)}
                  aria-pressed={filters.category === option.path}
                  onClick={() => updateFilters({ category: option.path })}
                >
                  <span className="min-w-0 truncate">{option.name}</span>
                  <span className="tabular shrink-0 text-[12px] text-muted">{option.count}</span>
                </button>
              </li>
            ))}
          </ul>
        </fieldset>

        {brandOptions.length > 0 && (
          <fieldset className="border-t border-line pt-5">
            <legend className={cn(legendClass, "float-left w-full")}>Marka</legend>
            <ul className="clear-both space-y-0.5">
              {visibleBrands.map((facet) => {
                const selected = filters.brandName === facet.value;
                return (
                  <li key={facet.value}>
                    <button type="button" className={optionClass(selected)} aria-pressed={selected} onClick={() => updateFilters({ brandName: selected ? "" : facet.value })}>
                      <span className="flex min-w-0 items-center gap-2">
                        <span className={cn("grid size-4 shrink-0 place-items-center rounded-xs border", selected ? "border-brand-700 bg-brand-700 text-white" : "border-line-strong bg-surface")} aria-hidden="true">
                          {selected && <Check className="size-3" strokeWidth={3} />}
                        </span>
                        <span className="truncate">{facet.value}</span>
                      </span>
                      <span className="tabular shrink-0 text-[12px] text-muted">{facet.count}</span>
                    </button>
                  </li>
                );
              })}
            </ul>
            {brandOptions.length > 8 && (
              <button type="button" className="mt-1.5 px-2.5 text-[13px] font-semibold text-brand-700 hover:underline" onClick={() => setBrandsExpanded((value) => !value)}>
                {brandsExpanded ? "Shfaq më pak" : `Shfaq të gjitha (${brandOptions.length})`}
              </button>
            )}
          </fieldset>
        )}

        {!storefront && (facets?.merchants.length ?? 0) > 0 && (
          <fieldset className="border-t border-line pt-5">
            <legend className={cn(legendClass, "float-left w-full")}>Dyqani</legend>
            <ul className="clear-both space-y-0.5">
              {facets?.merchants.map((merchant) => {
                const selected = filters.merchantId === merchant.id;
                return (
                  <li key={merchant.id}>
                    <button type="button" className={optionClass(selected)} aria-pressed={selected} onClick={() => updateFilters({ merchantId: selected ? "" : merchant.id })}>
                      <span className="truncate">{merchant.name}</span>
                      <span className="tabular shrink-0 text-[12px] text-muted">{merchant.count}</span>
                    </button>
                  </li>
                );
              })}
            </ul>
          </fieldset>
        )}

        {!storefront && (
          <fieldset className="border-t border-line pt-5">
            <legend className={cn(legendClass, "float-left w-full")}>Shitësi</legend>
            <div className="clear-both grid grid-cols-3 gap-1 rounded-md bg-canvas p-1">
              {[
                { value: "", label: "Të gjithë" },
                { value: "OWN", label: "ShopClass" },
                { value: "PARTNER", label: "Partnerët" },
              ].map((option) => (
                <button
                  type="button"
                  key={option.value || "all"}
                  aria-pressed={filters.merchantType === option.value}
                  className={cn("rounded-sm px-1 py-1.5 text-[12.5px] font-semibold", filters.merchantType === option.value ? "bg-surface text-ink shadow-card" : "text-muted hover:text-ink")}
                  onClick={() => updateFilters({ merchantType: option.value as MerchantType })}
                >
                  {option.label}
                </button>
              ))}
            </div>
          </fieldset>
        )}

        {(facets?.currencies.length ?? 0) > 1 || filters.currency ? (
          <div className="border-t border-line pt-5">
            <label className={cn(legendClass, "block")} htmlFor={`${idPrefix}-currency`}>Monedha</label>
            <NativeSelect
              id={`${idPrefix}-currency`}
              className="h-10 text-[14px]"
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

        <form className="border-t border-line pt-5" onSubmit={applyPriceRange} noValidate>
          <fieldset>
            <legend className={cn(legendClass, "float-left w-full")}>
              Çmimi {filters.currency || soleCurrency() ? `(${filters.currency || soleCurrency()})` : ""}
            </legend>
            <div className="clear-both flex items-center gap-2">
              <label className="min-w-0 flex-1">
                <span className="sr-only">Çmimi minimal</span>
                <Input
                  id={`${idPrefix}-min-price`}
                  className="h-10 text-[14px]"
                  type="number"
                  min="0"
                  step="0.01"
                  inputMode="decimal"
                  placeholder="Nga"
                  value={minPriceDraft}
                  onChange={(event) => setMinPriceDraft(event.target.value)}
                />
              </label>
              <span className="text-muted" aria-hidden="true">–</span>
              <label className="min-w-0 flex-1">
                <span className="sr-only">Çmimi maksimal</span>
                <Input
                  id={`${idPrefix}-max-price`}
                  className="h-10 text-[14px]"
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
            <Button type="submit" variant="secondary" size="sm" block className="mt-2">Apliko çmimin</Button>
          </fieldset>
          {filterError && <p className="mt-2 text-[12.5px] font-medium text-danger-600" role="alert">{filterError}</p>}
        </form>

        {hasActiveFilterState && (
          <div className="border-t border-line pt-4">
            <Button variant="ghost" size="sm" onClick={clearFilters}>Pastro të gjitha filtrat</Button>
          </div>
        )}
      </div>
    );
  }

  return (
    <main className="container-page pb-6 pt-4 sm:pt-6">
      <nav aria-label="Gjurma e navigimit" className="mb-3 text-[13px] text-muted">
        <ol className="flex flex-wrap items-center gap-1">
          <li><Link href="/" className="hover:text-brand-700 hover:underline">Kryefaqja</Link></li>
          <li aria-hidden="true"><ChevronRight className="size-3.5" /></li>
          {storefront ? (
            <li><Link href="/merchants" className="hover:text-brand-700 hover:underline">Dyqanet</Link></li>
          ) : (
            <>
              <li><Link href="/search" className="hover:text-brand-700 hover:underline">Produktet</Link></li>
              {categoryTrail.map((segment, index) => (
                <li key={`${segment}-${index}`} className="flex items-center gap-1">
                  <ChevronRight className="size-3.5" aria-hidden="true" />
                  <Link href={categoryHref(categoryTrail.slice(0, index + 1).join(" > "))} className="hover:text-brand-700 hover:underline">{segment}</Link>
                </li>
              ))}
            </>
          )}
        </ol>
      </nav>

      <header className="mb-5 flex min-w-0 items-center gap-4">
        {storefront && (
          <span className="relative size-16 shrink-0 overflow-hidden rounded-full border border-line bg-surface">
            <MerchantAvatar name={storefront.storeName} imageUrl={storefront.profileImageUrl} decorative />
          </span>
        )}
        <div className="min-w-0">
          <h1 className="text-2xl font-bold tracking-tight text-ink sm:text-[28px]">{heading}</h1>
          <p className="mt-0.5 text-[14px] text-muted" aria-live="polite">
            {storefront ? "Dyqan partner i verifikuar · " : ""}
            {loading ? "Po përditësohen rezultatet…" : `${total.toLocaleString("sq")} ${total === 1 ? "produkt" : "produkte"}`}
          </p>
        </div>
      </header>

      <div className="grid gap-6 lg:grid-cols-[260px_minmax(0,1fr)] lg:gap-8">
        <aside className="hidden lg:block" aria-label="Filtro rezultatet">
          <div className="sticky top-36 max-h-[calc(100dvh-10rem)] overflow-y-auto rounded-lg border border-line bg-surface p-4">
            {renderFilters("desktop")}
          </div>
        </aside>

        <section aria-labelledby="search-results-title" aria-busy={loading} className="min-w-0">
          {/* Product titles are h3: this keeps the outline h1 > h2 > h3. */}
          <h2 id="search-results-title" className="sr-only">Produktet e gjetura</h2>
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-line bg-surface px-3 py-2.5">
            <div className="flex items-center gap-3">
              <Sheet
                open={mobileFiltersOpen}
                onOpenChange={setMobileFiltersOpen}
                side="bottom"
                title="Filtrat"
                description={`${total} ${total === 1 ? "produkt" : "produkte"}`}
                trigger={
                  <Button variant="secondary" className="lg:hidden">
                    <SlidersHorizontal aria-hidden="true" />
                    Filtrat
                    {activeFilterCount > 0 && (
                      <span className="grid size-5 place-items-center rounded-full bg-brand-700 text-[11px] text-white">{activeFilterCount}</span>
                    )}
                  </Button>
                }
                footer={
                  <Button variant="primary" block size="lg" onClick={() => setMobileFiltersOpen(false)}>
                    Shfaq {total} {total === 1 ? "produkt" : "produkte"}
                  </Button>
                }
              >
                <div className="p-4">{renderFilters("mobile")}</div>
              </Sheet>
              <p className="hidden text-[13.5px] text-muted sm:block">
                {total === 0 ? "Asnjë rezultat" : `Shfaqen ${start}–${end} nga ${total}`}
              </p>
            </div>
            <label className="flex items-center gap-2" htmlFor="search-sort">
              <span className="hidden whitespace-nowrap text-[13px] text-muted sm:inline">Rendit sipas</span>
              <span className="sr-only sm:hidden">Rendit sipas</span>
              <NativeSelect
                id="search-sort"
                className="h-10 w-auto min-w-0 text-[14px] font-medium"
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
              </NativeSelect>
            </label>
          </div>

          {hasActiveFilterState && (
            <div className="mb-4 flex flex-wrap items-center gap-2" aria-label="Filtrat aktivë">
              {filters.category && <FilterChip key="category" label={categorySegments(filters.category).at(-1) ?? filters.category} onRemove={() => updateFilters({ category: "" })} />}
              {filters.brandName && <FilterChip key="brand" label={filters.brandName} onRemove={() => updateFilters({ brandName: "" })} />}
              {!storefront && filters.merchantId && <FilterChip key="merchant" label={facets?.merchants.find((merchant) => merchant.id === filters.merchantId)?.name ?? "Dyqani i zgjedhur"} onRemove={() => updateFilters({ merchantId: "" })} />}
              {filters.merchantType && <FilterChip key="merchantType" label={filters.merchantType === "OWN" ? "ShopClass" : "Partnerët"} onRemove={() => updateFilters({ merchantType: "" })} />}
              {filters.currency && <FilterChip key="currency" label={filters.currency} onRemove={() => updateFilters({ currency: "" })} />}
              {(filters.minPrice || filters.maxPrice) && <FilterChip key="price" label={["Çmimi", filters.minPrice && `nga ${minorToMajor(filters.minPrice)}`, filters.maxPrice && `deri ${minorToMajor(filters.maxPrice)}`].filter(Boolean).join(" ")} onRemove={() => {
                  setMinPriceDraft("");
                  setMaxPriceDraft("");
                  updateFilters({ minPrice: "", maxPrice: "" });
                }} />}
              {filters.sort !== "relevance" && <FilterChip key="sort" label={filters.sort === "newest" ? "Më të rejat" : filters.sort === "name-asc" ? "Emri: A–Z" : filters.sort === "price-asc" ? "Çmimi në rritje" : "Çmimi në zbritje"} onRemove={() => updateFilters({ sort: "relevance" })} />}
              <button type="button" className="px-1 text-[13px] font-semibold text-brand-700 hover:underline" onClick={clearFilters}>Pastro të gjitha</button>
            </div>
          )}

          {error ? (
            <Alert tone="danger" role="alert" className="items-center justify-between">
              <span><strong className="block">Kërkimi nuk u ngarkua</strong>Kontrollo lidhjen dhe provo përsëri.</span>
              <Button variant="secondary" size="sm" onClick={() => setRetry((value) => value + 1)}>Provo përsëri</Button>
            </Alert>
          ) : result?.items.length ? (
            <div className={cn("grid grid-cols-2 gap-3 transition-opacity sm:gap-4 md:grid-cols-3 xl:grid-cols-4", loading && "opacity-60")}>
              {result.items.map((product) => (
                <ProductCard key={product.id} product={product} />
              ))}
            </div>
          ) : loading ? (
            <div className="grid grid-cols-2 gap-3 sm:gap-4 md:grid-cols-3 xl:grid-cols-4" aria-hidden="true">
              {Array.from({ length: 8 }, (_, index) => (
                <div key={index} className="rounded-lg border border-line bg-surface p-3">
                  <Skeleton className="aspect-square w-full" />
                  <Skeleton className="mt-3 h-4 w-4/5" />
                  <Skeleton className="mt-2 h-5 w-1/3" />
                </div>
              ))}
            </div>
          ) : (
            <div className="rounded-lg border border-line bg-surface">
              <EmptyState
                icon={<SearchX aria-hidden="true" />}
                title="Nuk gjetëm produkte"
                description="Provo një fjalë tjetër, kontrollo drejtshkrimin ose hiq disa filtra."
                action={
                  <>
                    {hasActiveFilterState && <Button variant="primary" onClick={clearFilters}>Pastro filtrat</Button>}
                    <Link href="/search" className="inline-flex h-10 items-center px-4 text-sm font-semibold text-brand-700 hover:underline">Shfleto të gjitha produktet</Link>
                  </>
                }
              />
            </div>
          )}

          {(hasPrevious || hasNext) && (
            <nav className="mt-8 flex flex-wrap items-center justify-center gap-1.5" aria-label="Faqet e rezultateve">
              <Button variant="secondary" disabled={!hasPrevious || loading} onClick={() => goToPage(currentPage - 1)}>
                <ChevronLeft aria-hidden="true" /> <span className="hidden sm:inline">Më parë</span>
                <span className="sr-only sm:hidden">Faqja e mëparshme</span>
              </Button>
              {pageNumbers.map((page, index) => (
                <span key={page} className="flex items-center gap-1.5">
                  {index > 0 && page - pageNumbers[index - 1] > 1 && <span className="px-1 text-muted" aria-hidden="true">…</span>}
                  <button
                    type="button"
                    className={cn(
                      "tabular grid size-10 place-items-center rounded-md text-sm font-semibold",
                      page === currentPage ? "bg-brand-700 text-white" : "border border-line bg-surface text-ink hover:border-ink-soft",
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
                <span className="hidden sm:inline">Më pas</span>
                <span className="sr-only sm:hidden">Faqja tjetër</span>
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
      className="inline-flex max-w-full items-center gap-1.5 rounded-full border border-brand-200 bg-brand-50 py-1 pl-3 pr-2 text-[12.5px] font-medium text-brand-800 hover:border-brand-600"
      aria-label={`Hiq filtrin: ${label}`}
    >
      <span className="truncate">{label}</span>
      <X className="size-3.5 shrink-0" aria-hidden="true" />
    </button>
  );
}
