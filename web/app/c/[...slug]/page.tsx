import type { Metadata } from "next";
import { notFound } from "next/navigation";
import SearchResults from "../../search-results";
import { loadSearchResults } from "../../search-data";
import { categoryHref, categoryPathFromSlugs, categorySegments } from "../../category-tree";

type CategoryPageProps = { params: Promise<{ slug: string[] }> };

// Category pages (/c/teknologji/telefona) use on-demand ISR like product
// pages: rendered on first request, served from cache, regenerated in the
// background at most once a minute. Refinements (brand, price, sort, page)
// switch the URL to /search, which renders per request.
export const revalidate = 60;

export async function generateStaticParams() {
  return [];
}

async function resolveCategory(params: CategoryPageProps["params"]) {
  const { slug } = await params;
  // Non-canonical spellings are redirected by proxy.ts before reaching here.
  const path = categoryPathFromSlugs(slug);
  if (!path) notFound();
  return path;
}

export async function generateMetadata({ params }: CategoryPageProps): Promise<Metadata> {
  const path = await resolveCategory(params);
  const segments = categorySegments(path);
  const canonical = categoryHref(path);
  return {
    title: segments.at(-1),
    description: `Bli ${segments.join(" · ")} nga Pantreg dhe dyqanet partnere të verifikuara. Çmimet përfshijnë TVSH-në.`,
    alternates: { canonical, languages: { sq: canonical } },
  };
}

export default async function CategoryPage({ params }: CategoryPageProps) {
  const category = await resolveCategory(params);
  const parameters = new URLSearchParams({ q: "", sort: "relevance", limit: "24", offset: "0", category });
  const initial = await loadSearchResults(parameters, { revalidate: 60 });
  if (initial.unavailable && process.env.NODE_ENV === "production") {
    // Keep serving the last good cached page while search is down.
    throw new Error("Search unavailable; keeping the cached category page.");
  }

  return (
    <SearchResults
      key={category}
      initialQuery=""
      initialFilters={{
        category,
        brandName: "",
        merchantId: "",
        merchantType: "",
        currency: "",
        minPrice: "",
        maxPrice: "",
        onSale: false,
        sort: "relevance",
        offset: 0,
      }}
      initialResult={initial.data}
      initialError={initial.unavailable}
      initialCursor={initial.cursor}
    />
  );
}
