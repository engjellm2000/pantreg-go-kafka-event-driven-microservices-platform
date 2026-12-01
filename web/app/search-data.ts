import { enrichSearchItems } from "./catalog";
import { isSearchResponse, type SearchResponse } from "./search-types";

const searchParameters = [
  "q",
  "category",
  "brand",
  "merchantId",
  "merchantType",
  "currency",
  "minPrice",
  "maxPrice",
  "sort",
  "limit",
  "offset",
  "cursor",
] as const;

export async function loadSearchResults(
  parameters: URLSearchParams,
): Promise<{ data: SearchResponse | null; unavailable: boolean; cursor: string }> {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const target = new URL("/v1/search", gateway);
  for (const key of searchParameters) {
    const value = parameters.get(key);
    if (value !== null) target.searchParams.set(key, value);
  }

  try {
    const response = await fetch(target, { cache: "no-store" });
    if (!response.ok) return { data: null, unavailable: true, cursor: "" };
    const payload: unknown = await response.json();
    if (!isSearchResponse(payload)) return { data: null, unavailable: true, cursor: "" };
    return {
      data: { ...payload, items: await enrichSearchItems(payload.items) },
      unavailable: false,
      cursor: response.headers.get("X-Next-Cursor") ?? "",
    };
  } catch {
    return { data: null, unavailable: true, cursor: "" };
  }
}
