import Link from "next/link";
import ProductArtwork from "./product-artwork";
import HomeShowcaseStage from "./home-showcase-stage";
import HomeCarousel from "./home-carousel";
import ProductDiscovery from "./product-discovery";
import { getPopularProducts, getProducts } from "./catalog";
import { connection } from "next/server";
import FavoriteButton from "./favorite-button";
import ProductPrice from "./product-price";
import CartButton from "./cart-button";
import ProductIdentity from "./product-identity";
import MerchantAvatar from "./merchant-avatar";
import { getMerchantDirectory } from "./merchant-directory";
import { categoryHref, categorySegments, categoryTree } from "./category-tree";
import { formatPrice } from "./format-price";
import { headers } from "next/headers";
import ManagedHomepage from "./managed-homepage";
import { getHomepageConfiguration } from "./homepage-content";

const directionContract = `<!--
THESIS: ShopClass brings its own products and approved partner shops together, while all search and filtering happens on dedicated results pages.
OWN-WORLD: The Leather Ledger: parchment and linen, espresso anchors, oxblood emphasis, olive wayfinding, aged-brass rules, and the established sturdy sans.
STORY: Shoppers understand the shared marketplace, see seller and price clearly, discover live product stories, and choose a search, category, merchant, or seller path.
FIRST VIEWPORT: A large Albanian marketplace headline and search action face two product listings on an asymmetric leather stage, with restrained cursor-responsive depth on fine pointers; touch and reduced-motion views stay still, and sample listings remain explicitly labeled.
FORM: The sixth grounded structure from persuade surface roll 56f25e63: a stitched marketplace itinerary of catalog-derived shelves, compact category portals, merchant profiles, and a seller invitation; examples stay labeled and no full catalog or filter form appears on the landing.
-->`;

export default async function Home({ searchParams }: {
  searchParams: Promise<{ preview?: string }>;
}) {
  await connection();
  const previewDraft = (await searchParams).preview === "draft";
  const cookie = previewDraft ? (await headers()).get("cookie") ?? "" : "";
  const [{ products, previewMode }, merchantDirectory, homepageConfiguration] = await Promise.all([
    getProducts(),
    getMerchantDirectory(),
    getHomepageConfiguration(previewDraft, cookie),
  ]);
  if (previewDraft && !homepageConfiguration) {
    return <main className="home-page"><section className="landing-preview-unavailable" role="alert">
      <h1>Drafti nuk mund të shfaqet.</h1>
      <p>Kontrollo që je hyrë si administrator dhe provo ta ruash draftin përsëri.</p>
      <Link className="button" href="/admin/landing">Kthehu te redaktori</Link>
    </section></main>;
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
  const campaignPriority = ["Teknologji", "Bukuri & kujdes"];
  const campaignShelves = categoryTree
    .map(({ name: department }) => ({
      department,
      products: products
        .filter((product) => categorySegments(product.category)[0] === department)
        .slice(0, 4),
    }))
    .filter((shelf) => shelf.products.length > 0)
    .slice(0, 4);
  const featuredIds = new Set(featured.map((product) => product.id));
  const offerProducts = previewMode
    ? []
    : products
      .filter((product) =>
        typeof product.compareAtPriceMinor === "number" &&
        product.compareAtPriceMinor > product.priceMinor)
      .slice(0, 4);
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
    .slice(0, 4);
  shopClassPicks.forEach((product) => reservedProductIds.add(product.id));
  const visiblePopularProducts = popularProducts
    .filter((product) => !reservedProductIds.has(product.id))
    .slice(0, 4);
  const productShelves = categoryTree
    .map(({ name: department }) => ({
      department,
      products: products
        .filter((product) =>
          !reservedProductIds.has(product.id) &&
          categorySegments(product.category)[0] === department)
        .slice(0, 4),
    }))
    .filter((shelf) => shelf.products.length > 0)
    .slice(0, 4);
  return (
    <main className="home-page">
      <template dangerouslySetInnerHTML={{ __html: directionContract }} />

      <section className="home-hero" aria-labelledby="home-title">
        <div className="hero-copy">
          <h1 id="home-title">Zbulo diçka <span>tënden.</span></h1>
          <p>
            ShopClass dhe dyqane partnere të miratuara, bashkë në një vend.
            Shih kush e shet dhe sa kushton, pastaj zgjidh me qetësi.
          </p>
          <div className="hero-actions">
            <Link className="button" href="/search">Zbulo produktet <span aria-hidden="true">→</span></Link>
            <Link className="hero-text-link" href="/merchants">Njihu me dyqanet</Link>
          </div>
          <p className="hero-support-note">Çmimi dhe shitësi janë pjesë e çdo zgjedhjeje.</p>
        </div>

        <HomeShowcaseStage
          label={previewMode
            ? "Produkte shembull; katalogu real nuk është i disponueshëm"
            : "Produkte nga ShopClass dhe dyqanet partnere"}
        >
          <span className="hero-stage-caption">
            {previewMode ? "Shembuj ilustrues · jo për blerje" : "Produkt · çmim · shitës"}
          </span>
          {featured.map((product) => (
            <article className="hero-product-card" key={product.id}>
              <Link
                className="hero-product-link"
                href={`/products/${encodeURIComponent(product.id)}`}
                aria-label={`Shiko produktin ${product.name}`}
              >
                <ProductArtwork product={product} />
                <span className="hero-product-copy">
                  <span className={`hero-product-seller ${product.merchantType === "OWN" ? "own" : ""}`}>
                    {product.merchantType === "OWN" ? "ShopClass" : "Dyqan partner"}
                  </span>
                  {product.brandName && <small>Marka · {product.brandName}</small>}
                  <small>Shitet nga · {product.merchantName}</small>
                  <strong>{product.name}</strong>
                  <ProductPrice product={product} />
                </span>
              </Link>
              <div className="hero-favorite-action">
                <FavoriteButton product={product} compact />
              </div>
            </article>
          ))}
        </HomeShowcaseStage>
      </section>

      {campaignShelves.length > 0 && (
        <section className="home-campaigns" aria-labelledby="home-campaigns-title">
          <div className="home-campaigns-heading">
            <h2 id="home-campaigns-title">Një treg. Shumë mënyra për të zbuluar.</h2>
            <p>Hap një kategori dhe gjej zgjedhjet nga ShopClass dhe dyqanet partnere.</p>
          </div>
          <HomeCarousel
            id="home-campaigns"
            label="Fushatat sipas kategorisë"
            trackClassName="home-campaign-track"
            showDots
          >
            {campaignShelves.map((shelf, index) => (
              <Link
                className={`home-campaign home-campaign-${["technology", "care", "saddle", "brass"][index]}`}
                href={categoryHref(shelf.department)}
                key={shelf.department}
              >
                <span className="home-campaign-copy">
                  <strong>
                    {index === 0
                      ? "Teknologji për ritmin tënd."
                      : index === 1
                        ? "Kujdesi yt, zgjedhjet e tua."
                        : `Zbulo zgjedhjet në ${shelf.department}.`}
                  </strong>
                  <span>{shelf.department}</span>
                  <span className="home-campaign-action">Zbulo kategorinë <span aria-hidden="true">↗</span></span>
                  {previewMode && <small>Shembuj ilustrues · jo për blerje</small>}
                </span>
                <span className="home-campaign-art" aria-hidden="true">
                  <ProductArtwork product={shelf.products[0]} />
                </span>
              </Link>
            ))}
          </HomeCarousel>
        </section>
      )}

      {offerProducts.length > 0 && (
        <section className="home-shelf home-shelf-offers" aria-labelledby="home-offers-title">
          <div className="home-shelf-header">
            <div>
              <h2 id="home-offers-title">Ofertat e momentit.</h2>
              <p>Çmime promocionale të shënuara nga dyqanet në katalog.</p>
            </div>
            <Link className="home-shelf-link" href="/search">
              Shfleto të gjitha <span aria-hidden="true">→</span>
            </Link>
          </div>
          <HomeCarousel id="home-offers" label="Ofertat e momentit" trackClassName="home-carousel-products">
            {offerProducts.map((product) => {
              const previousPrice = product.compareAtPriceMinor ?? product.priceMinor;
              return (
                <article className="product-card home-shelf-card home-offer-card" key={product.id}>
                  <Link
                    className="product-card-link"
                    href={`/products/${encodeURIComponent(product.id)}`}
                    aria-label={`Shiko ofertën për ${product.name}`}
                  >
                    <ProductArtwork product={product} />
                    <span className="home-offer-badge">Në ofertë</span>
                  </Link>
                  <small className="product-category">{categorySegments(product.category).slice(1).join(" · ")}</small>
                  <h3><Link href={`/products/${encodeURIComponent(product.id)}`}>{product.name}</Link></h3>
                  <ProductIdentity product={product} compact />
                  <div className="home-offer-price">
                    <ProductPrice product={product} />
                    <del aria-label={`Çmimi para ofertës ${formatPrice(previousPrice, product.currency)}`}>
                      {formatPrice(previousPrice, product.currency)}
                    </del>
                  </div>
                  <div className="favorite-cart-actions">
                    <FavoriteButton product={product} compact />
                    <CartButton product={product} compact />
                  </div>
                </article>
              );
            })}
          </HomeCarousel>
        </section>
      )}

      {shopClassPicks.length > 0 && (
        <section className="home-shelf home-shelf-primary home-picks" aria-labelledby="home-picks-title">
          <div className="home-shelf-header">
            <div>
              <h2 id="home-picks-title">Zgjedhjet tona.</h2>
              <p>
                Një përzgjedhje nga ShopClass dhe dyqanet partnere.
                {previewMode ? " Shembuj ilustrues; produktet reale nuk janë të disponueshme tani." : ""}
              </p>
            </div>
            <Link className="home-shelf-link" href="/search">
              Zbulo më shumë <span aria-hidden="true">→</span>
            </Link>
          </div>
          <HomeCarousel id="home-picks" label="Zgjedhjet tona" trackClassName="home-carousel-products">
            {shopClassPicks.map((product) => (
              <article className="product-card home-shelf-card" key={product.id}>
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
                <small className="product-category">{categorySegments(product.category).slice(1).join(" · ")}</small>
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
          </HomeCarousel>
        </section>
      )}

      <section className="market-proof" aria-labelledby="market-proof-title">
        <div className="market-proof-heading">
          <h2 id="market-proof-title">Shih qartë. Zgjidh lirshëm.</h2>
          <p>Një treg i përbashkët, me informacionin kryesor aty ku të duhet.</p>
        </div>
        <ul className="market-proof-points">
          <li>
            <strong>Shitësi është i dukshëm</strong>
            <span>ShopClass ose një dyqan partner i miratuar, te vetë listimi.</span>
          </li>
          <li>
            <strong>Çmimi, përpara vendimit</strong>
            <span>Kontrollo ofertën përpara se ta shtosh produktin në shportë.</span>
          </li>
          <li>
            <strong>Porosit sipas mënyrës tënde</strong>
            <span>Mund të vazhdosh edhe si mysafir, pa krijuar llogari.</span>
          </li>
        </ul>
      </section>

      {visiblePopularProducts.length > 0 && (
        <section className="home-shelf home-shelf-secondary" aria-labelledby="popular-products-title">
          <div className="home-shelf-header">
            <div>
              <h2 id="popular-products-title">Të kërkuara nga blerësit.</h2>
              <p>Listime partnerësh me të paktën pesë porosi të paguara gjatë 30 ditëve të fundit.</p>
            </div>
            <Link className="home-shelf-link" href="/search?merchantType=PARTNER">
              Shfleto partnerët <span aria-hidden="true">→</span>
            </Link>
          </div>
          <HomeCarousel id="home-popular" label="Produktet më të kërkuara" trackClassName="home-carousel-products">
            {visiblePopularProducts.map((product) => (
              <article className="product-card home-shelf-card" key={product.id}>
                <Link
                  className="product-card-link"
                  href={`/products/${encodeURIComponent(product.id)}`}
                  aria-label={`Shiko ${product.name}`}
                >
                  <ProductArtwork product={product} />
                  <span className="merchant-badge">Partner</span>
                </Link>
                <small className="product-category">{categorySegments(product.category).slice(1).join(" · ")}</small>
                <h3><Link href={`/products/${encodeURIComponent(product.id)}`}>{product.name}</Link></h3>
                <ProductIdentity product={product} compact />
                <div className="buy">
                  <ProductPrice product={product} />
                  <div className="favorite-cart-actions">
                    <FavoriteButton product={product} compact />
                    <CartButton product={product} compact />
                  </div>
                </div>
              </article>
            ))}
          </HomeCarousel>
        </section>
      )}

      {productShelves.map((shelf, shelfIndex) => (
        <section
          className={`home-shelf ${shelfIndex % 2 === 0 ? "home-shelf-primary" : "home-shelf-secondary"}`}
          key={shelf.department}
          aria-labelledby={`home-shelf-title-${shelfIndex}`}
        >
          <div className="home-shelf-header">
            <div>
              <h2 id={`home-shelf-title-${shelfIndex}`}>{shelf.department}</h2>
              <p>
                {previewMode
                  ? "Produkte shembull; katalogu real nuk është i disponueshëm tani."
                  : "Listime aktuale, me markën dhe shitësin pranë çdo produkti."}
              </p>
            </div>
            <Link className="home-shelf-link" href={categoryHref(shelf.department)}>
              Shiko të gjitha <span aria-hidden="true">→</span>
            </Link>
          </div>
          <HomeCarousel
            id={`home-category-${shelfIndex}`}
            label={`Produktet në kategorinë ${shelf.department}`}
            trackClassName="home-carousel-products"
          >
            {shelf.products.map((product) => (
              <article className="product-card home-shelf-card" key={product.id}>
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
                <small className="product-category">
                  {categorySegments(product.category).slice(1).join(" · ") || shelf.department}
                </small>
                <h3>
                  <Link href={`/products/${encodeURIComponent(product.id)}`}>{product.name}</Link>
                </h3>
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
          </HomeCarousel>
        </section>
      ))}

      <section className="home-category-route" id="kategorite" aria-labelledby="categories-title">
        <div className="home-category-heading">
          <div>
            <h2 id="categories-title">Çfarë po kërkon sot?</h2>
            <p>Nis nga një kategori. Zgjedhjet dhe filtrat e plotë të presin te rezultatet.</p>
          </div>
          <Link className="home-shelf-link" href="/search">
            Shfleto produktet <span aria-hidden="true">→</span>
          </Link>
        </div>
        <nav className="home-category-links" aria-label="Kategoritë e produkteve">
          {categoryTree.map((department) => (
            <Link href={categoryHref(department.name)} key={department.name}>
              <span>{department.name}</span>
              <span aria-hidden="true">↗</span>
            </Link>
          ))}
        </nav>
      </section>

      <ProductDiscovery previewMode={previewMode} />

      {merchantDirectory.merchants.length > 0 && (
        <section className="seller-section" aria-labelledby="seller-showcase-title">
          <div className="section-heading">
            <h2 id="seller-showcase-title">Shfleto sipas shitësit.</h2>
            <p>Njihu me dyqanet e miratuara dhe shfleto listimet e secilit.</p>
          </div>
          <div className="seller-links">
            {merchantDirectory.merchants.slice(0, 4).map((merchant) => {
              return (
                <Link
                  className="seller-link"
                  href={`/search?merchantId=${encodeURIComponent(merchant.id)}`}
                  key={merchant.id}
                  aria-label={`Shfleto produktet nga ${merchant.storeName}`}
                >
                  <MerchantAvatar name={merchant.storeName} imageUrl={merchant.profileImageUrl} decorative />
                  <span className="seller-link-copy">
                    <strong>{merchant.storeName}</strong>
                    <small>Shfleto produktet e dyqanit</small>
                  </span>
                  <span className="seller-link-arrow" aria-hidden="true">→</span>
                </Link>
              );
            })}
          </div>
          <Link className="home-shelf-link merchant-directory-more" href="/merchants">
            Shiko të gjithë shitësit <span aria-hidden="true">→</span>
          </Link>
        </section>
      )}

      <section className="shopping-guide" aria-labelledby="shopping-guide-title">
        <div className="shopping-guide-intro">
          <h2 id="shopping-guide-title">Një zgjedhje e mirë fillon me qartësi.</h2>
          <p>
            Krahaso listimet, kontrollo shitësin dhe çmimin, pastaj porosit në mënyrën
            që të përshtatet. Llogaria nuk është kusht.
          </p>
          <Link className="guide-track-link" href="/orders/track">
            Ndiq porosinë <span aria-hidden="true">→</span>
          </Link>
        </div>
        <ol className="shopping-guide-steps">
          <li>
            <div>
              <h3>Nis me kërkimin tënd</h3>
              <p>Kërko produktin ose hap një kategori që të intereson.</p>
            </div>
          </li>
          <li>
            <div>
              <h3>Shiko kush shet</h3>
              <p>Emri i dyqanit dhe çmimi janë pranë produktit.</p>
            </div>
          </li>
          <li>
            <div>
              <h3>Vendos vetë</h3>
              <p>Shto në shportë dhe përfundo porosinë me ose pa llogari.</p>
            </div>
          </li>
        </ol>
      </section>

      <section className="partners" id="partnere" aria-labelledby="partners-title">
        <div>
          <h2 id="partners-title">Ke një dyqan? Le ta zbulojnë më shumë njerëz.</h2>
          <p>
            Apliko për t’u bërë shitës partner në ShopClass. Pas miratimit, mund të krijosh
            dhe të menaxhosh listimet e tua në të njëjtin treg.
          </p>
          <Link className="button" href="/seller">Apliko si shitës <span aria-hidden="true">→</span></Link>
        </div>
        <div className="partner-note">
          Aplikimet dhe listimet shqyrtohen nga ekipi i ShopClass.
        </div>
      </section>
    </main>
  );
}
