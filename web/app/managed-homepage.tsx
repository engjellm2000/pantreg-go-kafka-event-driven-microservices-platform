import Link from "next/link";
import type { StoreProduct } from "./cart-provider";
import CartButton from "./cart-button";
import FavoriteButton from "./favorite-button";
import HomeCarousel from "./home-carousel";
import HomeShowcaseStage from "./home-showcase-stage";
import MerchantAvatar from "./merchant-avatar";
import ProductDiscovery from "./product-discovery";
import ProductArtwork from "./product-artwork";
import ProductIdentity from "./product-identity";
import ProductPrice from "./product-price";
import { categoryHref, categoryPathMatches, categorySegments } from "./category-tree";
import { formatPrice } from "./format-price";
import type { HomepageConfiguration, HomepageSection } from "./homepage-content";
import type { MerchantProfile } from "./merchant-directory";

type Props = {
  configuration: HomepageConfiguration;
  products: StoreProduct[];
  popularProducts: StoreProduct[];
  merchants: MerchantProfile[];
  previewMode?: boolean;
};

function ProductCard({ product, previewMode = false, offer = false }: {
  product: StoreProduct;
  previewMode?: boolean;
  offer?: boolean;
}) {
  const previousPrice = product.compareAtPriceMinor ?? product.priceMinor;
  return (
    <article className={`product-card home-shelf-card${offer ? " home-offer-card" : ""}`} key={product.id}>
      <Link
        className="product-card-link"
        href={`/products/${encodeURIComponent(product.id)}`}
        aria-label={`Shiko ${product.name}`}
      >
        <ProductArtwork product={product} />
        {offer
          ? <span className="home-offer-badge">Në ofertë</span>
          : <span className={`merchant-badge ${product.merchantType === "OWN" ? "own" : ""}`}>
              {product.merchantType === "OWN" ? "ShopClass" : "Partner"}
            </span>}
      </Link>
      <small className="product-category">{categorySegments(product.category).slice(1).join(" · ")}</small>
      <h3><Link href={`/products/${encodeURIComponent(product.id)}`}>{product.name}</Link></h3>
      <ProductIdentity product={product} compact />
      {offer
        ? <>
            <div className="home-offer-price">
              <ProductPrice product={product} />
              <del aria-label={`Çmimi para ofertës ${formatPrice(previousPrice, product.currency)}`}>
                {formatPrice(previousPrice, product.currency)}
              </del>
            </div>
            <div className="favorite-cart-actions">
              <FavoriteButton product={product} compact />
              <CartButton product={product} compact disabled={previewMode} />
            </div>
          </>
        : <div className="buy">
            <ProductPrice product={product} />
            <div className="favorite-cart-actions">
              <FavoriteButton product={product} compact />
              <CartButton product={product} compact disabled={previewMode} />
            </div>
          </div>}
    </article>
  );
}

function sectionProducts(
  section: HomepageSection,
  products: StoreProduct[],
  alreadyShown: Set<string>,
) {
  if (section.type === "offers") {
    return products
      .filter((product) =>
        typeof product.compareAtPriceMinor === "number" &&
        product.compareAtPriceMinor > product.priceMinor)
      .slice(0, 8);
  }
  if (section.type === "category_products") {
    return products
      .filter((product) =>
        !alreadyShown.has(product.id) && categoryPathMatches(product.category, section.category))
      .slice(0, 8);
  }
  if (section.productIds.length > 0) {
    const productsById = new Map(products.map((product) => [product.id, product]));
    return section.productIds
      .map((productId) => productsById.get(productId))
      .filter((product): product is StoreProduct => product !== undefined);
  }
  return products.filter((product) => !alreadyShown.has(product.id)).slice(0, 4);
}

function ProductSection({ section, selectedProducts, previewMode }: {
  section: HomepageSection;
  selectedProducts: StoreProduct[];
  previewMode: boolean;
}) {
  if (selectedProducts.length === 0) return null;
  const href = section.cta.href || (section.type === "category_products" ? categoryHref(section.category) : "/search");
  return (
    <section className={`home-shelf ${section.type === "offers" ? "home-shelf-offers" : "home-shelf-primary"}`} aria-labelledby={`${section.id}-title`}>
      <div className="home-shelf-header">
        <div>
          <h2 id={`${section.id}-title`}>{section.title}</h2>
          {section.description && <p>{section.description}</p>}
        </div>
        {section.cta.label && <Link className="home-shelf-link" href={href}>
          {section.cta.label} <span aria-hidden="true">→</span>
        </Link>}
      </div>
      <HomeCarousel id={`landing-${section.id}`} label={section.title} trackClassName="home-carousel-products">
        {selectedProducts.map((product) => (
          <ProductCard key={product.id} product={product} previewMode={previewMode} offer={section.type === "offers"} />
        ))}
      </HomeCarousel>
    </section>
  );
}

function renderSection(
  section: HomepageSection,
  products: StoreProduct[],
  popularProducts: StoreProduct[],
  merchants: MerchantProfile[],
  previewMode: boolean,
  alreadyShown: Set<string>,
) {
  if (!section.enabled) return null;

  if (section.type === "hero") {
    const featuredProducts = sectionProducts(section, products, alreadyShown).slice(0, 2);
    featuredProducts.forEach((product) => alreadyShown.add(product.id));
    return (
      <section className="home-hero" aria-labelledby={`${section.id}-title`} key={section.id}>
        <div className="hero-copy">
          <h1 id={`${section.id}-title`}>{section.title}</h1>
          <p>{section.description}</p>
          <div className="hero-actions">
            <Link className="button" href={section.cta.href || "/search"}>
              {section.cta.label || "Zbulo produktet"} <span aria-hidden="true">→</span>
            </Link>
          </div>
          <p className="hero-support-note">Çmimi dhe shitësi janë pjesë e çdo zgjedhjeje.</p>
        </div>
        <HomeShowcaseStage label="Produkte nga ShopClass dhe dyqanet partnere">
          <span className="hero-stage-caption">Produkt · çmim · shitës</span>
          {featuredProducts.map((product) => (
            <article className="hero-product-card" key={product.id}>
              <Link className="hero-product-link" href={`/products/${encodeURIComponent(product.id)}`}>
                <ProductArtwork product={product} />
                <span className="hero-product-copy">
                  <span className={`hero-product-seller ${product.merchantType === "OWN" ? "own" : ""}`}>
                    {product.merchantType === "OWN" ? "ShopClass" : "Dyqan partner"}
                  </span>
                  <small>Shitet nga · {product.merchantName}</small>
                  <strong>{product.name}</strong>
                  <ProductPrice product={product} />
                </span>
              </Link>
              <div className="hero-favorite-action"><FavoriteButton product={product} compact /></div>
            </article>
          ))}
        </HomeShowcaseStage>
      </section>
    );
  }

  if (section.type === "product_collection" || section.type === "offers" ||
      section.type === "category_products" || section.type === "popular_products") {
    const availableProducts = section.type === "popular_products" ? popularProducts : products;
    const selectedProducts = sectionProducts(section, availableProducts, alreadyShown);
    selectedProducts.forEach((product) => alreadyShown.add(product.id));
    return <ProductSection key={section.id} section={section} selectedProducts={selectedProducts} previewMode={previewMode} />;
  }

  if (section.type === "category_campaigns") {
    if (section.categories.length === 0) return null;
    return (
      <section className="home-campaigns" aria-labelledby={`${section.id}-title`} key={section.id}>
        <div className="home-campaigns-heading">
          <h2 id={`${section.id}-title`}>{section.title}</h2>
          {section.description && <p>{section.description}</p>}
        </div>
        <HomeCarousel
          id={`landing-campaigns-${section.id}`}
          label={section.title}
          trackClassName="home-campaign-track"
          showDots
        >
          {section.categories.map((category, index) => {
            const product = products.find((candidate) => categoryPathMatches(candidate.category, category));
            const styles = ["technology", "care", "saddle", "brass"];
            return (
              <Link
                className={`home-campaign home-campaign-${styles[index % styles.length]}`}
                href={categoryHref(category)}
                key={category}
              >
                <span className="home-campaign-copy">
                  <strong>{category}</strong>
                  <span>{category}</span>
                  <span className="home-campaign-action">Zbulo kategorinë <span aria-hidden="true">↗</span></span>
                </span>
                <span className="home-campaign-art" aria-hidden="true">
                  {product ? <ProductArtwork product={product} /> : <span className="landing-campaign-mark">SC</span>}
                </span>
              </Link>
            );
          })}
        </HomeCarousel>
      </section>
    );
  }

  if (section.type === "category_links") {
    if (section.categories.length === 0) return null;
    return (
      <section className="home-category-route" aria-labelledby={`${section.id}-title`} key={section.id}>
        <div className="home-category-heading">
          <div>
            <h2 id={`${section.id}-title`}>{section.title}</h2>
            {section.description && <p>{section.description}</p>}
          </div>
        </div>
        <nav className="home-category-links" aria-label={section.title}>
          {section.categories.map((category) => (
            <Link href={categoryHref(category)} key={category}>
              <span>{category}</span><span aria-hidden="true">↗</span>
            </Link>
          ))}
        </nav>
      </section>
    );
  }

  if (section.type === "promo_banner") {
    return (
      <section className="partners landing-promo" key={section.id} aria-labelledby={`${section.id}-title`}>
        <div>
          <h2 id={`${section.id}-title`}>{section.title}</h2>
          <p>{section.description}</p>
          {section.cta.label && <Link className="button" href={section.cta.href || "/search"}>
            {section.cta.label} <span aria-hidden="true">→</span>
          </Link>}
        </div>
        <div className="partner-note">ShopClass · Treg i përbashkët</div>
      </section>
    );
  }

  if (section.type === "trust_points") {
    return (
      <section className="market-proof" aria-labelledby={`${section.id}-title`} key={section.id}>
        <div className="market-proof-heading">
          <h2 id={`${section.id}-title`}>{section.title}</h2>
          <p>{section.description}</p>
        </div>
        <ul className="market-proof-points">
          {(section.items ?? []).map((item, index) => (
            <li key={`${section.id}-item-${index}`}><strong>{item.title}</strong><span>{item.description}</span></li>
          ))}
        </ul>
      </section>
    );
  }

  if (section.type === "product_discovery") {
    const recommendations = (popularProducts.length > 0 ? popularProducts : products)
      .filter((product) => !alreadyShown.has(product.id));
    recommendations.forEach((product) => alreadyShown.add(product.id));
    return (
      <ProductDiscovery
        key={section.id}
        relatedProducts={recommendations}
        idPrefix={section.id}
        recentTitle={section.title}
        recentDescription={section.description || "Produktet që ke parë në këtë pajisje."}
        recommendationsTitle={section.items?.[0]?.title}
        recommendationsDescription={section.items?.[0]?.description}
        previewMode={previewMode}
      />
    );
  }

  if (section.type === "seller_directory") {
    if (merchants.length === 0) return null;
    return (
      <section className="seller-section" aria-labelledby={`${section.id}-title`} key={section.id}>
        <div className="section-heading">
          <h2 id={`${section.id}-title`}>{section.title}</h2>
          <p>{section.description}</p>
        </div>
        <div className="seller-links">
          {merchants.slice(0, 4).map((merchant) => (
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
          ))}
        </div>
        <Link className="home-shelf-link merchant-directory-more" href="/merchants">
          Shiko të gjithë shitësit <span aria-hidden="true">→</span>
        </Link>
      </section>
    );
  }

  if (section.type === "shopping_guide") {
    return (
      <section className="shopping-guide" aria-labelledby={`${section.id}-title`} key={section.id}>
        <div className="shopping-guide-intro">
          <h2 id={`${section.id}-title`}>{section.title}</h2>
          <p>{section.description}</p>
          {section.cta.label && <Link className="guide-track-link" href={section.cta.href || "/orders/track"}>
            {section.cta.label} <span aria-hidden="true">→</span>
          </Link>}
        </div>
        <ol className="shopping-guide-steps">
          {(section.items ?? []).map((item, index) => (
            <li key={`${section.id}-step-${index}`}><div><h3>{item.title}</h3><p>{item.description}</p></div></li>
          ))}
        </ol>
      </section>
    );
  }

  return (
    <section className="market-proof landing-editorial" key={section.id} aria-labelledby={`${section.id}-title`}>
      <div className="market-proof-heading">
        <h2 id={`${section.id}-title`}>{section.title}</h2>
        <p>{section.description}</p>
      </div>
    </section>
  );
}

export default function ManagedHomepage({
  configuration,
  products,
  popularProducts,
  merchants,
  previewMode = false,
}: Props) {
  const alreadyShown = new Set<string>();
  return (
    <main className="home-page">
      {previewMode && <div className="landing-preview-banner" role="status">
        Pamje paraprake e draftit · Nuk është publikuar ende.
        <Link href="/admin/landing">Kthehu te redaktori</Link>
      </div>}
      {configuration.sections.map((section) =>
        renderSection(section, products, popularProducts, merchants, previewMode, alreadyShown))}
    </main>
  );
}
