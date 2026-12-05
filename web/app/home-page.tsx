import { ButtonLink } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/primitives";
import { getPopularProducts, getProducts } from "./catalog";
import { getMerchantDirectory } from "./merchant-directory";
import { categoryHref, categorySegments, categoryTree } from "./category-tree";
import { HomeHero, HomeStats, HomeSteps, HomeFinale, PromoTiles, CategoryTiles, ProductShelf, MerchantStrip, SellerBanner, HomeDiscovery } from "./home-sections";
import { discountPercent } from "./product-card";
import { safeProductImageUrls } from "./product-images";
import { STANDARD_DELIVERY_FEE_MINOR } from "./delivery";
import { formatPrice } from "./format-price";
import ManagedHomepage from "./managed-homepage";
import { categoryPaths, loadCategoryTree } from "./stocked-categories";
import { getHomepageConfiguration } from "./homepage-content";
import styles from "./home-page.module.css";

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
  const [{ products, previewMode, hasMore }, merchantDirectory, homepageConfiguration, stockedTree] = await Promise.all([
    getProducts(),
    getMerchantDirectory(),
    getHomepageConfiguration(previewDraft, cookie),
    loadCategoryTree(),
  ]);
  if (previewMode && !previewDraft && process.env.NODE_ENV === "production") {
    // The public home is cached. Throwing keeps the last good page in the
    // cache instead of replacing it with sample products while the catalog
    // is unreachable; with no cached copy yet, the error page offers a retry.
    throw new Error("Catalog unavailable; keeping the cached home page.");
  }
  if (previewDraft && !homepageConfiguration) {
    return <main className={`${styles.emptyPage} container-page`}><EmptyState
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
      stockedCategories={categoryPaths(stockedTree)}
    />;
  }
  // The hero leads with the deepest real discount, so the slogan has an offer
  // to point at; without offers it shows one product from each kind of seller.
  const bestDeal = previewMode ? undefined : products
    .filter((product) => discountPercent(product) > 0)
    .sort((a, b) => discountPercent(b) - discountPercent(a))[0];
  const featured = [
    bestDeal,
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
        !featuredIds.has(product.id) &&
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
  // Photos for the category bubbles and promo tiles: products that have one.
  const withPhoto = previewMode ? [] : products.filter((product) => safeProductImageUrls(product.imageUrls).length > 0);
  const inDepartment = (department: string) =>
    withPhoto.filter((product) => categorySegments(product.category)[0] === categorySegments(department)[0]);
  const departmentNames = stockedTree.map((department) => department.name);
  const pictures = Object.fromEntries(departmentNames
    .map((name) => [name, inDepartment(name)[0]] as const)
    .filter((entry): entry is readonly [string, (typeof products)[number]] => entry[1] !== undefined));
  const promoTiles = departmentNames
    .map((department) => ({
      department,
      count: products.filter((product) => categorySegments(product.category)[0] === categorySegments(department)[0]).length,
      products: inDepartment(department).slice(1, 3),
    }))
    .filter((tile) => tile.products.length === 2)
    .sort((a, b) => b.count - a.count)
    .slice(0, 3);
  // Two more hero banners, each with photos of products not shown yet.
  const heroIds = new Set(featured.map((product) => product.id));
  const fresh = withPhoto.filter((product) => !heroIds.has(product.id));
  const slides = fresh.length >= 6 ? [
    {
      kicker: "Paguaj në dorëzim",
      title: "Paguaj kur të vjen pakoja.",
      text: "Pa kartë dhe pa parapagim: i paguan korrierit në derë. Kthimin e kërkon direkt nga llogaria.",
      cta: { label: "Fillo blerjen", href: "/search" },
      products: fresh.slice(0, 3),
    },
    {
      kicker: "Shumë dyqane, një shportë",
      title: "Krejt dyqanet në një vend.",
      text: `Pantreg dhe dyqane partnere të verifikuara. Dërgesa kushton ${formatPrice(STANDARD_DELIVERY_FEE_MINOR, "EUR")} për çdo dyqan, pa surpriza në fund.`,
      cta: { label: "Shiko dyqanet", href: "/merchants" },
      products: fresh.slice(3, 6),
    },
  ] : [];
  return (
    <main className={`${styles.page} container-page`}>
      <HomeHero
        featured={featured}
        previewMode={previewMode}
        accent="Rrembe ofertën."
        title="Gjithçka që të duhet, nga dyqane që mund t'u besosh."
        description="Çmime të qarta me TVSH, shitës të verifikuar dhe pagesë në dorëzim. Gjej, krahaso dhe porosit në pak minuta."
        slides={slides}
      />
      {!previewMode && (
        <HomeStats
          products={products.length}
          moreProducts={hasMore}
          // Shops with products on sale now, Pantreg included.
          stores={new Set(products.map((product) => product.merchantName)).size}
          categories={stockedTree.length}
          bestDiscount={bestDeal ? discountPercent(bestDeal) : 0}
        />
      )}
      <CategoryTiles departments={departmentNames} pictures={pictures} />
      {previewMode && (
        <p className={styles.previewNotice} role="status">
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
          description="Një përzgjedhje nga Pantreg dhe dyqanet partnere."
          href="/search"
          products={shopClassPicks}
          previewMode={previewMode}
          deferred={offerProducts.length > 0}
        />
      )}
      <PromoTiles tiles={promoTiles} />
      <HomeSteps />
      {visiblePopularProducts.length > 0 && (
        <ProductShelf
          id="home-popular"
          title="Më të kërkuarat"
          description="Listime partnerësh me të paktën pesë porosi të paguara në 30 ditët e fundit."
          href="/search?merchantType=PARTNER"
          products={visiblePopularProducts}
          previewMode={previewMode}
          deferred
        />
      )}
      {productShelves.map((shelf, shelfIndex) => (
        <ProductShelf
          key={shelf.department}
          id={`home-category-${shelfIndex}`}
          title={shelf.department}
          href={categoryHref(shelf.department)}
          products={shelf.products}
          previewMode={previewMode}
          deferred
        />
      ))}
      <HomeDiscovery previewMode={previewMode} />
      {merchantDirectory.merchants.length > 0 && <MerchantStrip merchants={merchantDirectory.merchants.slice(0, 6)} />}
      <HomeFinale />
      <SellerBanner />
    </main>
  );
}
