import { ButtonLink } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/primitives";
import { getPopularProducts, getProducts } from "./catalog";
import { getMerchantDirectory } from "./merchant-directory";
import { categorySegments, categoryTree } from "./category-tree";
import { HomeHero, CategoryTiles, ProductShelf, MerchantStrip, SellerBanner, HomeDiscovery } from "./home-sections";
import ManagedHomepage from "./managed-homepage";
import { getHomepageConfiguration } from "./homepage-content";

/**
 * Renders the storefront home page. The public home is cached (see
 * app/storefront-home/[edition]/page.tsx, which "/" is rewritten to); the
 * admin draft preview renders per request (app/preview/landing/page.tsx).
 */
export default async function HomePage({
  previewDraft = false,
  cookie = "",
}: {
  previewDraft?: boolean;
  cookie?: string;
}) {
  const [{ products, previewMode }, merchantDirectory, homepageConfiguration] = await Promise.all([
    getProducts(),
    getMerchantDirectory(),
    getHomepageConfiguration(previewDraft, cookie),
  ]);
  if (previewMode && !previewDraft && process.env.NODE_ENV === "production") {
    // The public home is cached. Throwing keeps the last good page in the
    // cache instead of replacing it with sample products while the catalog
    // is unreachable; with no cached copy yet, the error page offers a retry.
    throw new Error("Catalog unavailable; keeping the cached home page.");
  }
  if (previewDraft && !homepageConfiguration) {
    return <main className="container-page py-16"><EmptyState
      as="h1"
      title="Drafti nuk mund të shfaqet."
      description="Kontrollo që je hyrë si administrator dhe provo ta ruash draftin përsëri."
      action={<ButtonLink href="/admin/landing" variant="primary">Kthehu te redaktori</ButtonLink>}
    /></main>;
  }
  const popularProducts = previewMode ? [] : await getPopularProducts(products);
  if (homepageConfiguration) {
    return <ManagedHomepage
      configuration={homepageConfiguration}
      products={products}
      popularProducts={popularProducts}
      merchants={merchantDirectory.merchants}
      previewMode={previewDraft || previewMode}
    />;
  }
  const featured = [
    products.find((product) => product.merchantType === "OWN"),
    products.find((product) => product.merchantType === "PARTNER"),
    ...products,
  ]
    .filter((product): product is (typeof products)[number] => product !== undefined)
    .filter((product, index, list) =>
      list.findIndex((candidate) => candidate.id === product.id) === index)
    .slice(0, 2);
  const featuredIds = new Set(featured.map((product) => product.id));
  const offerProducts = previewMode
    ? []
    : products
      .filter((product) =>
        typeof product.compareAtPriceMinor === "number" &&
        product.compareAtPriceMinor > product.priceMinor)
      .slice(0, 8);
  const reservedProductIds = new Set([
    ...featuredIds,
    ...offerProducts.map((product) => product.id),
  ]);
  const shopClassPicks = [
    products.find((product) => product.merchantType === "OWN" && !reservedProductIds.has(product.id)),
    ...categoryTree.map(({ name: department }) =>
      products.find((product) =>
        !reservedProductIds.has(product.id) &&
        categorySegments(product.category)[0] === department)),
    ...products.filter((product) => !reservedProductIds.has(product.id)),
  ]
    .filter((product): product is (typeof products)[number] => product !== undefined)
    .filter((product, index, list) =>
      list.findIndex((candidate) => candidate.id === product.id) === index)
    .slice(0, 8);
  shopClassPicks.forEach((product) => reservedProductIds.add(product.id));
  const visiblePopularProducts = popularProducts
    .filter((product) => !reservedProductIds.has(product.id))
    .slice(0, 8);
  const productShelves = categoryTree
    .map(({ name: department }) => ({
      department,
      products: products
        .filter((product) =>
          !reservedProductIds.has(product.id) &&
          categorySegments(product.category)[0] === department)
        .slice(0, 8),
    }))
    .filter((shelf) => shelf.products.length > 0)
    .slice(0, 3);
  return (
    <main className="container-page space-y-10 pb-4 pt-4 sm:space-y-12 sm:pt-6">
      <HomeHero featured={featured} previewMode={previewMode} />
      <CategoryTiles departments={categoryTree.map((department) => department.name)} />
      {previewMode && (
        <p className="rounded-md border border-warning-600/25 bg-warning-50 px-4 py-3 text-[13.5px] text-warning-600" role="status">
          Katalogu real nuk është i disponueshëm tani. Produktet më poshtë janë shembuj ilustrues dhe nuk mund të blihen.
        </p>
      )}
      {offerProducts.length > 0 && (
        <ProductShelf
          id="home-offers"
          title="Ofertat e momentit"
          description="Çmime promocionale të shënuara nga dyqanet."
          href="/search"
          products={offerProducts}
          previewMode={previewMode}
          tone="deal"
        />
      )}
      {shopClassPicks.length > 0 && (
        <ProductShelf
          id="home-picks"
          title="Zgjedhjet tona"
          description="Një përzgjedhje nga ShopClass dhe dyqanet partnere."
          href="/search"
          products={shopClassPicks}
          previewMode={previewMode}
        />
      )}
      {visiblePopularProducts.length > 0 && (
        <ProductShelf
          id="home-popular"
          title="Më të kërkuarat"
          description="Listime partnerësh me të paktën pesë porosi të paguara në 30 ditët e fundit."
          href="/search?merchantType=PARTNER"
          products={visiblePopularProducts}
          previewMode={previewMode}
        />
      )}
      {productShelves.map((shelf, shelfIndex) => (
        <ProductShelf
          key={shelf.department}
          id={`home-category-${shelfIndex}`}
          title={shelf.department}
          href={`/search?category=${encodeURIComponent(shelf.department)}`}
          products={shelf.products}
          previewMode={previewMode}
        />
      ))}
      <HomeDiscovery previewMode={previewMode} />
      {merchantDirectory.merchants.length > 0 && <MerchantStrip merchants={merchantDirectory.merchants.slice(0, 6)} />}
      <SellerBanner />
    </main>
  );
}
