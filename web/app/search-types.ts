import type { StoreProduct } from "./cart-provider";

export type SearchProduct = StoreProduct & { sku: string };

export type SearchFacet = {
  value: string;
  count: number;
};

export type SearchMerchantFacet = {
  id: string;
  name: string;
  count: number;
};

export type SearchFacets = {
  categories: SearchFacet[];
  brands?: SearchFacet[];
  merchantTypes: SearchFacet[];
  merchants: SearchMerchantFacet[];
  currencies: SearchFacet[];
  /** Results on offer, ignoring the on-offer filter itself. */
  onSale?: number;
  /** Cheapest and dearest result, ignoring the price filter itself. */
  priceRange?: { minMinor: number; maxMinor: number };
};

export type SearchResponse = {
  query: string;
  items: SearchProduct[];
  count: number;
  total: number;
  limit: number;
  offset: number;
  facets: SearchFacets;
  /** The query as searched when a misspelt word was corrected ("iphnoe" -> "iphone"). */
  correctedQuery?: string;
  /** Nothing matched as typed; these are the closest matches. */
  relaxed?: boolean;
};

export type SearchPageResponse = Pick<SearchResponse, "query" | "items" | "count" | "limit" | "offset" | "correctedQuery" | "relaxed"> &
  Partial<Pick<SearchResponse, "total" | "facets">>;

export function isSearchProduct(value: unknown): value is SearchProduct {
  if (typeof value !== "object" || value === null) return false;
  const product = value as Record<string, unknown>;
  return (
    typeof product.id === "string" &&
    typeof product.sku === "string" &&
    typeof product.name === "string" &&
    typeof product.category === "string" &&
    typeof product.priceMinor === "number" &&
    Number.isFinite(product.priceMinor) &&
    product.priceMinor >= 0 &&
    typeof product.currency === "string" &&
    typeof product.merchantName === "string" &&
    (product.merchantType === "OWN" || product.merchantType === "PARTNER")
  );
}

function isFacet(value: unknown): value is SearchFacet {
  if (typeof value !== "object" || value === null) return false;
  const facet = value as Record<string, unknown>;
  return (
    typeof facet.value === "string" &&
    typeof facet.count === "number" &&
    Number.isInteger(facet.count)
  );
}

function isMerchantFacet(value: unknown): value is SearchMerchantFacet {
  if (typeof value !== "object" || value === null) return false;
  const merchant = value as Record<string, unknown>;
  return (
    typeof merchant.id === "string" &&
    typeof merchant.name === "string" &&
    typeof merchant.count === "number" &&
    Number.isInteger(merchant.count)
  );
}

export function isSearchResponse(value: unknown): value is SearchResponse {
  return isSearchPageResponse(value) && typeof value.total === "number" && isSearchFacets(value.facets);
}

export function isSearchPageResponse(value: unknown): value is SearchPageResponse {
  if (typeof value !== "object" || value === null) return false;
  const response = value as Record<string, unknown>;
  const hasMetadata = Object.hasOwn(response, "total") && Object.hasOwn(response, "facets");
  const metadataIsAbsent = !Object.hasOwn(response, "total") && !Object.hasOwn(response, "facets");
  return (
    typeof response.query === "string" &&
    Array.isArray(response.items) &&
    response.items.every(isSearchProduct) &&
    typeof response.count === "number" &&
    Number.isInteger(response.count) &&
    typeof response.limit === "number" &&
    typeof response.offset === "number" &&
    ((hasMetadata &&
      typeof response.total === "number" &&
      Number.isInteger(response.total) &&
      isSearchFacets(response.facets)) ||
      metadataIsAbsent)
  );
}

function isSearchFacets(value: unknown): value is SearchFacets {
  if (typeof value !== "object" || value === null) return false;
  const facets = value as Record<string, unknown>;
  return (
    Array.isArray(facets.categories) &&
    facets.categories.every(isFacet) &&
    (facets.brands === undefined || (Array.isArray(facets.brands) && facets.brands.every(isFacet))) &&
    Array.isArray(facets.merchantTypes) &&
    facets.merchantTypes.every(isFacet) &&
    Array.isArray(facets.merchants) &&
    facets.merchants.every(isMerchantFacet) &&
    Array.isArray(facets.currencies) &&
    facets.currencies.every(isFacet)
  );
}

export function isSearchSuggestionList(value: unknown): value is { items: SearchProduct[] } {
  return (
    typeof value === "object" &&
    value !== null &&
    Array.isArray((value as Record<string, unknown>).items) &&
    ((value as Record<string, unknown>).items as unknown[]).every(isSearchProduct)
  );
}
