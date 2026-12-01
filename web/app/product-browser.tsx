"use client";

import { useEffect, useMemo, useState, type FormEvent } from "react";
import Link from "next/link";
import CartButton from "./cart-button";
import type { StoreProduct } from "./cart-provider";
import { formatPrice } from "./format-price";
import ProductArtwork from "./product-artwork";
import FavoriteButton from "./favorite-button";
import ProductIdentity from "./product-identity";
import ProductPrice from "./product-price";
import {
  categoryOptionsFromFacets,
  categoryPath,
  categoryPathMatches,
  categorySegments,
} from "./category-tree";

type MerchantFilter = "ALL" | "OWN" | "PARTNER";
type ProductSort = "catalog" | "price-asc" | "price-desc" | "name-asc";

function parsePriceMinor(value: string): number | null {
  if (!value.trim()) return null;
  const parsed = Number(value);
  const minor = Math.round(parsed * 100);
  return Number.isFinite(parsed) && parsed >= 0 && Number.isSafeInteger(minor)
    ? minor
    : Number.NaN;
}

function isProductSort(value: string): value is ProductSort {
  return value === "catalog" ||
    value === "price-asc" ||
    value === "price-desc" ||
    value === "name-asc";
}

export default function ProductBrowser({
  products,
  previewMode,
  hasMore,
}: {
  products: StoreProduct[];
  previewMode: boolean;
  hasMore: boolean;
}) {
  const [loadedProducts, setLoadedProducts] = useState(products);
  const [canLoadMore, setCanLoadMore] = useState(hasMore);
  const [loadingMore, setLoadingMore] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [nextCursor, setNextCursor] = useState("");
  const [query, setQuery] = useState("");
  const [appliedQuery, setAppliedQuery] = useState("");
  const [merchant, setMerchant] = useState<MerchantFilter>("ALL");
  const [category, setCategory] = useState("");
  const [sort, setSort] = useState<ProductSort>("catalog");
  const [minPriceDraft, setMinPriceDraft] = useState("");
  const [maxPriceDraft, setMaxPriceDraft] = useState("");
  const [priceRange, setPriceRange] = useState<{ min: number | null; max: number | null }>({
    min: null,
    max: null,
  });
  const [priceError, setPriceError] = useState("");

  useEffect(() => {
    const timer = window.setTimeout(() => setAppliedQuery(query), 120);
    return () => window.clearTimeout(timer);
  }, [query]);

  const categories = useMemo(
    () => categoryOptionsFromFacets(loadedProducts.map((product) => ({ value: product.category, count: 1 }))),
    [loadedProducts],
  );
  const selectedCategory = categorySegments(category);
  const categoryDepartments = categories.filter((option) => option.depth === 0);
  const categoryGroups = categories.filter((option) => option.parentPath === selectedCategory[0]);
  const categoryLeaves = categories.filter((option) =>
    option.parentPath === categoryPath(selectedCategory.slice(0, 2)));

  const filtered = useMemo(() => {
    const normalizedQuery = appliedQuery.trim().toLocaleLowerCase("sq");
    const matches = loadedProducts.filter((product) => {
      const matchesMerchant = merchant === "ALL" || product.merchantType === merchant;
      const matchesCategory = !category || categoryPathMatches(product.category, category);
      const matchesMinPrice = priceRange.min === null || product.priceMinor >= priceRange.min;
      const matchesMaxPrice = priceRange.max === null || product.priceMinor <= priceRange.max;
      const searchable = `${product.name} ${product.brandName ?? ""} ${product.category} ${product.merchantName}`
        .toLocaleLowerCase("sq");
      return matchesMerchant && matchesCategory && matchesMinPrice && matchesMaxPrice &&
        searchable.includes(normalizedQuery);
    });
    if (sort === "catalog") return matches;
    return matches.sort((left, right) => {
      if (sort === "name-asc") {
        return left.name.localeCompare(right.name, "sq");
      }
      const priceDifference = left.priceMinor - right.priceMinor;
      return (sort === "price-asc" ? priceDifference : -priceDifference) ||
        left.name.localeCompare(right.name, "sq");
    });
  }, [loadedProducts, appliedQuery, merchant, category, priceRange, sort]);

  const hasActiveFilters = Boolean(
    query.trim() ||
    appliedQuery.trim() ||
    merchant !== "ALL" ||
    category ||
    priceRange.min !== null ||
    priceRange.max !== null ||
    sort !== "catalog",
  );

  function applyPriceRange(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const min = parsePriceMinor(minPriceDraft);
    const max = parsePriceMinor(maxPriceDraft);
    if (Number.isNaN(min) || Number.isNaN(max)) {
      setPriceError("Shkruaj çmime të vlefshme zero ose më të mëdha.");
      return;
    }
    if (min !== null && max !== null && min > max) {
      setPriceError("Çmimi minimal nuk mund të jetë më i lartë se çmimi maksimal.");
      return;
    }
    setPriceRange({ min, max });
    setPriceError("");
  }

  function clearFilters() {
    setQuery("");
    setAppliedQuery("");
    setMerchant("ALL");
    setCategory("");
    setSort("catalog");
    setMinPriceDraft("");
    setMaxPriceDraft("");
    setPriceRange({ min: null, max: null });
    setPriceError("");
  }

  function clearPriceFilter() {
    setMinPriceDraft("");
    setMaxPriceDraft("");
    setPriceRange({ min: null, max: null });
    setPriceError("");
  }

  async function loadMore() {
    setLoadingMore(true);
    setLoadError("");
    try {
      const parameters = new URLSearchParams({ limit: "24" });
      if (nextCursor) parameters.set("cursor", nextCursor);
      else parameters.set("offset", String(loadedProducts.length));
      const response = await fetch(`/api/products?${parameters}`);
      if (!response.ok) throw new Error("Catalog request failed");
      const result: unknown = await response.json();
      if (!Array.isArray(result)) throw new Error("Invalid catalog response");
      const nextProducts = result.filter(
        (product): product is StoreProduct =>
          typeof product?.id === "string" &&
          typeof product?.name === "string" &&
          typeof product?.priceMinor === "number" &&
          Number.isFinite(product.priceMinor) &&
          product.priceMinor >= 0 &&
          typeof product?.currency === "string" &&
          typeof product?.merchantName === "string" &&
          (product?.merchantType === "OWN" || product?.merchantType === "PARTNER") &&
          typeof product?.category === "string" &&
          (product?.brandName === undefined || typeof product.brandName === "string"),
      );
      setLoadedProducts((current) => [...current, ...nextProducts]);
      setCanLoadMore(response.headers.get("X-Has-More") === "true");
      setNextCursor(response.headers.get("X-Next-Cursor") ?? "");
    } catch {
      setLoadError("Katalogu nuk u ngarkua. Provo përsëri.");
    } finally {
      setLoadingMore(false);
    }
  }

  const filters: { label: string; value: MerchantFilter }[] = [
    { label: "Të gjitha", value: "ALL" },
    { label: "Nga ShopClass", value: "OWN" },
    { label: "Nga partnerët", value: "PARTNER" },
  ];

  return (
    <>
      {previewMode && (
        <p className="preview-note" role="status">
          Po shfaqim produkte shembull sepse katalogu nuk është i disponueshëm tani.
        </p>
      )}
      <div className="product-controls">
        <label className="product-search">
          <span>Kërko produkte</span>
          <input
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Emër, kategori ose shitës"
          />
        </label>
        <div className="pills" role="group" aria-label="Filtro sipas shitësit">
          {filters.map((filter) => (
            <button
              key={filter.value}
              type="button"
              aria-pressed={merchant === filter.value}
              onClick={() => setMerchant(filter.value)}
            >
              {filter.label}
            </button>
          ))}
        </div>
      </div>

      <div className="catalog-category-controls">
        <span className="catalog-category-label">Shfleto sipas kategorisë</span>
        <div className="catalog-category-selects">
          <label>
            <span>Departamenti</span>
            <select
              value={selectedCategory[0] ?? ""}
              onChange={(event) => setCategory(event.currentTarget.value)}
            >
              <option value="">Të gjitha</option>
              {categoryDepartments.map((option) => (
                <option key={option.path} value={option.path}>{option.name}</option>
              ))}
            </select>
          </label>
          {selectedCategory[0] && (
            <label>
              <span>Kategoria</span>
              <select
                value={selectedCategory.length > 1 ? categoryPath(selectedCategory.slice(0, 2)) : ""}
                onChange={(event) => setCategory(event.currentTarget.value || categoryPath(selectedCategory.slice(0, 1)))}
              >
                <option value="">Të gjitha nënkategoritë</option>
                {categoryGroups.map((option) => (
                  <option key={option.path} value={option.path}>{option.name}</option>
                ))}
              </select>
            </label>
          )}
          {selectedCategory.length > 1 && categoryLeaves.length > 0 && (
            <label>
              <span>Nënkategoria</span>
              <select
                value={selectedCategory.length > 2 ? category : ""}
                onChange={(event) => setCategory(event.currentTarget.value || categoryPath(selectedCategory.slice(0, 2)))}
              >
                <option value="">Të gjitha nënkategoritë</option>
                {categoryLeaves.map((option) => (
                  <option key={option.path} value={option.path}>{option.name}</option>
                ))}
              </select>
            </label>
          )}
        </div>
      </div>

      <form className="catalog-price-filter" noValidate onSubmit={applyPriceRange}>
        <fieldset>
          <legend>Filtro sipas çmimit (EUR)</legend>
          <label>
            <span className="sr-only">Çmimi minimal në euro</span>
            <input
              type="number"
              min="0"
              step="0.01"
              inputMode="decimal"
              placeholder="Nga"
              aria-invalid={Boolean(priceError)}
              aria-describedby={priceError ? "catalog-price-error" : undefined}
              value={minPriceDraft}
              onChange={(event) => {
                setMinPriceDraft(event.target.value);
                setPriceError("");
              }}
            />
          </label>
          <label>
            <span className="sr-only">Çmimi maksimal në euro</span>
            <input
              type="number"
              min="0"
              step="0.01"
              inputMode="decimal"
              placeholder="Deri"
              aria-invalid={Boolean(priceError)}
              aria-describedby={priceError ? "catalog-price-error" : undefined}
              value={maxPriceDraft}
              onChange={(event) => {
                setMaxPriceDraft(event.target.value);
                setPriceError("");
              }}
            />
          </label>
          <button className="catalog-price-apply" type="submit">Apliko çmimin</button>
        </fieldset>
        {priceError && <p id="catalog-price-error" className="catalog-price-error" role="alert">{priceError}</p>}
      </form>

      {hasActiveFilters && (
        <div className="catalog-active-filters" aria-label="Filtrat aktivë">
          {appliedQuery.trim() && (
            <button
              type="button"
              aria-label={`Hiq filtrin e kërkimit ${appliedQuery.trim()}`}
              onClick={() => {
                setQuery("");
                setAppliedQuery("");
              }}
            >
              <span>Kërkim: {appliedQuery.trim()}</span>
              <b aria-hidden="true">×</b>
            </button>
          )}
          {merchant !== "ALL" && (
            <button
              type="button"
              aria-label="Hiq filtrin sipas shitësit"
              onClick={() => setMerchant("ALL")}
            >
              <span>{merchant === "OWN" ? "ShopClass" : "Partnerët"}</span>
              <b aria-hidden="true">×</b>
            </button>
          )}
          {category && (
            <button
              type="button"
              aria-label={`Hiq kategorinë ${category}`}
              onClick={() => setCategory("")}
            >
              <span>{category}</span>
              <b aria-hidden="true">×</b>
            </button>
          )}
          {(priceRange.min !== null || priceRange.max !== null) && (
            <button
              type="button"
              aria-label="Hiq filtrin sipas çmimit"
              onClick={clearPriceFilter}
            >
              <span>
                Çmimi:
                {" "}
                {priceRange.min !== null ? formatPrice(priceRange.min, "EUR") : "0 €"}
                {" – "}
                {priceRange.max !== null ? formatPrice(priceRange.max, "EUR") : "pa kufi"}
              </span>
              <b aria-hidden="true">×</b>
            </button>
          )}
          {sort !== "catalog" && (
            <button
              type="button"
              aria-label="Rikthe renditjen e katalogut"
              onClick={() => setSort("catalog")}
            >
              <span>
                {sort === "price-asc"
                  ? "Çmimi: i ulët"
                  : sort === "price-desc"
                    ? "Çmimi: i lartë"
                    : "Emri: A–Z"}
              </span>
              <b aria-hidden="true">×</b>
            </button>
          )}
        </div>
      )}

      <div className="catalog-results-toolbar">
        <div className="catalog-results-summary">
          <p className="results-count" aria-live="polite">
            {filtered.length} {filtered.length === 1 ? "produkt" : "produkte"}
          </p>
          {hasActiveFilters && filtered.length > 0 && (
            <button className="text-button catalog-clear-filters" type="button" onClick={clearFilters}>
              Pastro filtrat
            </button>
          )}
        </div>
        <label className="catalog-sort">
          <span>Rendit sipas</span>
          <select
            value={sort}
            onChange={(event) => {
              if (isProductSort(event.currentTarget.value)) {
                setSort(event.currentTarget.value);
              }
            }}
          >
            <option value="catalog">Renditja e katalogut</option>
            <option value="price-asc">Çmimi: nga i ulëti</option>
            <option value="price-desc">Çmimi: nga i larti</option>
            <option value="name-asc">Emri: A–Z</option>
          </select>
        </label>
      </div>

      {filtered.length ? (
        <div className="grid">
          {filtered.map((product) => (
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
              <small className="product-category">{categorySegments(product.category).join(" · ")}</small>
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
      ) : (
        <div className="no-results">
          <h3>Nuk gjetëm produkte</h3>
          <p>Provo një kërkim tjetër ose shfaq të gjitha produktet.</p>
          <button className="text-button" type="button" onClick={clearFilters}>
            Pastro filtrat
          </button>
        </div>
      )}
      {canLoadMore && !previewMode && (
        <div className="catalog-load-more">
          {loadError && <p role="alert">{loadError}</p>}
          <button className="button" type="button" onClick={loadMore} disabled={loadingMore}>
            {loadingMore ? "Po ngarkohen produktet…" : "Shfaq më shumë produkte"}
          </button>
        </div>
      )}
    </>
  );
}
