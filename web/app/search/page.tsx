import type { Metadata } from "next";
import SearchResults from "../search-results";
import { loadSearchResults } from "../search-data";

export const metadata: Metadata = {
  title: "Kërko produkte",
  description: "Kërko dhe filtro produktet e Pantreg dhe partnerëve.",
  robots: { index: false, follow: true },
};

type SearchParams = Record<string, string | string[] | undefined>;
type SortOrder = "relevance" | "newest" | "price-asc" | "price-desc" | "name-asc" | "discount";

function firstValue(value: string | string[] | undefined) {
  return Array.isArray(value) ? value[0] ?? "" : value ?? "";
}

export default async function SearchPage({
  searchParams,
}: {
  searchParams: Promise<SearchParams>;
}) {
  const raw = await searchParams;
  const query = firstValue(raw.q).trim();
  const category = firstValue(raw.category);
  const brandName = firstValue(raw.brand).trim();
  const merchantTypeValue = firstValue(raw.merchantType);
  const merchantType = merchantTypeValue === "OWN" || merchantTypeValue === "PARTNER"
    ? merchantTypeValue
    : "";
  const merchantId = firstValue(raw.merchantId);
  const currency = firstValue(raw.currency);
  const minPrice = firstValue(raw.minPrice);
  const maxPrice = firstValue(raw.maxPrice);
  const sortValue = firstValue(raw.sort);
  const sort: SortOrder = sortValue === "newest" || sortValue === "price-asc" ||
    sortValue === "price-desc" || sortValue === "name-asc" || sortValue === "discount" ? sortValue : "relevance";
  const onSale = firstValue(raw.onSale) === "1";
  const offset = firstValue(raw.offset) || "0";
  const cursor = firstValue(raw.cursor);
  const parameters = new URLSearchParams({ q: query, sort, limit: "24", offset });
  if (cursor) parameters.set("cursor", cursor);
  if (category) parameters.set("category", category);
  if (brandName) parameters.set("brand", brandName);
  if (merchantId) parameters.set("merchantId", merchantId);
  if (merchantType) parameters.set("merchantType", merchantType);
  if (currency) parameters.set("currency", currency);
  if (minPrice) parameters.set("minPrice", minPrice);
  if (maxPrice) parameters.set("maxPrice", maxPrice);
  if (onSale) parameters.set("onSale", "1");
  const initial = await loadSearchResults(parameters);

  return (
    <SearchResults
      key={query}
      initialQuery={query}
      initialFilters={{
        category,
        brandName,
        merchantId,
        merchantType,
        currency,
        minPrice,
        maxPrice,
        onSale,
        sort,
        offset: Number.parseInt(offset, 10) || 0,
      }}
      initialResult={initial.data}
      initialError={initial.unavailable}
      initialCursor={initial.cursor}
    />
  );
}
