import type { Metadata } from "next";
import SearchResults from "../search-results";
import { loadSearchResults } from "../search-data";

// Every listing on offer, biggest discount first. Rendered per request (it is
// never built ahead, when Search may be unreachable); the search results
// themselves are cached for a minute.
export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Oferta",
  description: "Produktet në ofertë nga Pantreg dhe dyqanet partnere, me çmimin para ofertës. Çmimet përfshijnë TVSH-në.",
  alternates: { canonical: "/oferta" },
};

export default async function OffersPage() {
  const parameters = new URLSearchParams({ q: "", sort: "discount", limit: "24", offset: "0", onSale: "1" });
  const initial = await loadSearchResults(parameters, { revalidate: 60 });

  return (
    <SearchResults
      initialQuery=""
      initialFilters={{
        category: "",
        brandName: "",
        merchantId: "",
        merchantType: "",
        currency: "",
        minPrice: "",
        maxPrice: "",
        onSale: true,
        sort: "discount",
        offset: 0,
      }}
      initialResult={initial.data}
      initialError={initial.unavailable}
      initialCursor={initial.cursor}
    />
  );
}
