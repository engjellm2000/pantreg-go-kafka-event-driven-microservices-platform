import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import SearchResults from "../../search-results";
import { getMerchantDirectory, type MerchantProfile } from "../../merchant-directory";
import { loadSearchResults } from "../../search-data";

type SearchParams = Record<string, string | string[] | undefined>;

function firstValue(value: string | string[] | undefined) {
  return Array.isArray(value) ? value[0] ?? "" : value ?? "";
}

function safeOffset(value: string) {
  if (!/^\d{1,7}$/.test(value)) return 0;
  const parsed = Number(value);
  return Number.isSafeInteger(parsed) && parsed <= 1_000_000 ? parsed : 0;
}

function sortOrder(value: string) {
  return value === "newest" || value === "price-asc" || value === "price-desc" || value === "name-asc"
    ? value
    : "relevance";
}

async function findMerchant(id: string) {
  const { merchants } = await getMerchantDirectory();
  return merchants.find((merchant) => merchant.id === id) ?? null;
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;
  const merchant = await findMerchant(id);
  const storeName = merchant?.storeName ?? "Dyqani";
  const description = `Shfleto produktet dhe ofertat nga ${storeName} në ShopClass.`;
  const canonical = `/merchants/${encodeURIComponent(id)}`;

  return {
    title: storeName,
    description,
    alternates: { canonical },
    openGraph: { title: storeName, description, type: "website", locale: "sq_AL" },
  };
}

const directionContract = `<!--
THESIS: An approved seller becomes a browsable destination, not a merchant filter with no identity.
OWN-WORLD: ShopClass parchment, espresso, aged-brass diamond portraits, and the existing search controls.
STORY: Shoppers recognize the store, refine its real listings, and continue to product details.
FIRST VIEWPORT: Store portrait and name lead the catalog; the listing count anchors the opposite edge.
FORM: Extension of the merchant directory and catalog search, preserving their established composition and behavior.
-->`;

export default async function MerchantStorefrontPage({
  params,
  searchParams,
}: {
  params: Promise<{ id: string }>;
  searchParams: Promise<SearchParams>;
}) {
  const { id } = await params;
  if (!id.trim() || id.length > 128) notFound();

  const raw = await searchParams;
  const category = firstValue(raw.category);
  const brandName = firstValue(raw.brand).trim();
  const merchantType = "";
  const currency = firstValue(raw.currency);
  const minPrice = firstValue(raw.minPrice);
  const maxPrice = firstValue(raw.maxPrice);
  const sort = sortOrder(firstValue(raw.sort));
  const offset = safeOffset(firstValue(raw.offset));
  const cursor = firstValue(raw.cursor);
  const parameters = new URLSearchParams({
    q: "",
    merchantId: id,
    sort,
    limit: "24",
    offset: String(offset),
  });
  if (cursor) parameters.set("cursor", cursor);
  if (category) parameters.set("category", category);
  if (brandName) parameters.set("brand", brandName);
  if (merchantType) parameters.set("merchantType", merchantType);
  if (currency) parameters.set("currency", currency);
  if (minPrice) parameters.set("minPrice", minPrice);
  if (maxPrice) parameters.set("maxPrice", maxPrice);

  const [directory, initial] = await Promise.all([
    getMerchantDirectory(),
    loadSearchResults(parameters),
  ]);
  const merchantFromDirectory = directory.merchants.find((merchant) => merchant.id === id);
  const merchantFromCatalog = initial.data?.facets.merchants.find((merchant) => merchant.id === id);
  const storefront: MerchantProfile | null = merchantFromDirectory ?? (merchantFromCatalog
    ? { id, storeName: merchantFromCatalog.name }
    : null);

  if (!storefront && !directory.unavailable && !initial.unavailable) notFound();
  if (!storefront) {
    return (
      <main className="merchant-storefront-unavailable">
        <h1>Dyqani nuk mund të ngarkohet</h1>
        <p>Informacioni i dyqanit nuk është i disponueshëm tani. Provo përsëri pas pak.</p>
        <Link className="text-button" href="/merchants">Kthehu te shitësit</Link>
      </main>
    );
  }

  return (
    <>
      <template dangerouslySetInnerHTML={{ __html: directionContract }} />
      <SearchResults
        key={storefront.id}
        initialQuery=""
        initialFilters={{
          category,
          brandName,
          merchantId: storefront.id,
          merchantType,
          currency,
          minPrice,
          maxPrice,
          sort,
          offset,
        }}
        initialResult={initial.data}
        initialError={initial.unavailable}
        initialCursor={initial.cursor}
        storefront={storefront}
      />
    </>
  );
}
