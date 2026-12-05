import Link from "next/link";
import { CheckCircle2 } from "@/components/icons";
import type { StoreProduct } from "./cart-provider";
import ProductDiscovery from "./product-discovery";
import { clientProduct } from "./client-product";
import { categoryHref, categoryPathMatches } from "./category-tree";
import type { HomepageConfiguration, HomepageSection } from "./homepage-content";
import type { MerchantProfile } from "./merchant-directory";
import { CategoryTiles, HomeHero, MerchantStrip, ProductShelf, SellerBanner } from "./home-sections";
import { SectionHeading } from "./home-carousel";
import styles from "./managed-homepage.module.css";

type Props = {
  configuration: HomepageConfiguration;
  products: StoreProduct[];
  popularProducts: StoreProduct[];
  merchants: MerchantProfile[];
  previewMode?: boolean;
  /** Category paths that have products; tiles for the others are left out. */
  stockedCategories?: Set<string>;
};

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
  return products.filter((product) => !alreadyShown.has(product.id)).slice(0, 8);
}

function renderSection(
  section: HomepageSection,
  products: StoreProduct[],
  popularProducts: StoreProduct[],
  merchants: MerchantProfile[],
  previewMode: boolean,
  alreadyShown: Set<string>,
  stockedCategories?: Set<string>,
  shelves: { count: number } = { count: 0 },
) {
  if (!section.enabled) return null;

  if (section.type === "hero") {
    const featuredProducts = sectionProducts(section, products, alreadyShown).slice(0, 2);
    featuredProducts.forEach((product) => alreadyShown.add(product.id));
    return (
      <HomeHero
        key={section.id}
        featured={featuredProducts}
        previewMode={previewMode}
        titleId={`${section.id}-title`}
        title={section.title}
        description={section.description}
        ctaLabel={section.cta.label || "Zbulo produktet"}
        ctaHref={section.cta.href || "/search"}
      />
    );
  }

  if (section.type === "product_collection" || section.type === "offers" ||
      section.type === "category_products" || section.type === "popular_products") {
    const availableProducts = section.type === "popular_products" ? popularProducts : products;
    const selectedProducts = sectionProducts(section, availableProducts, alreadyShown);
    selectedProducts.forEach((product) => alreadyShown.add(product.id));
    if (selectedProducts.length === 0) return null;
    const href = section.cta.href || (section.type === "category_products" ? categoryHref(section.category) : "/search");
    return (
      <ProductShelf
        key={section.id}
        id={`landing-${section.id}`}
        title={section.title}
        description={section.description || undefined}
        href={href}
        actionLabel={section.cta.label || ""}
        products={selectedProducts}
        previewMode={previewMode}
        tone={section.type === "offers" ? "deal" : undefined}
        deferred={shelves.count++ > 0}
      />
    );
  }

  if (section.type === "category_campaigns" || section.type === "category_links") {
    const categories = stockedCategories
      ? section.categories.filter((category) => stockedCategories.has(category))
      : section.categories;
    if (categories.length === 0) return null;
    return (
      <CategoryTiles
        key={section.id}
        id={`${section.id}-title`}
        title={section.title}
        description={section.description || undefined}
        departments={categories}
      />
    );
  }

  if (section.type === "promo_banner") {
    return (
      <SellerBanner
        key={section.id}
        id={`${section.id}-title`}
        title={section.title}
        description={section.description}
        ctaLabel={section.cta.label}
        ctaHref={section.cta.href || "/search"}
      />
    );
  }

  if (section.type === "trust_points" || section.type === "shopping_guide") {
    const items = section.items ?? [];
    return (
      <section key={section.id} aria-labelledby={`${section.id}-title`} className={styles.section}>
        <SectionHeading
          id={`${section.id}-title`}
          title={section.title}
          description={section.description}
          action={section.type === "shopping_guide" && section.cta.label ? (
            <Link className={styles.ctaLink} href={section.cta.href || "/orders/track"}>{section.cta.label}</Link>
          ) : undefined}
        />
        {items.length > 0 && (
          <ol className={styles.steps}>
            {items.map((item, index) => (
              <li key={`${section.id}-item-${index}`} className={styles.step}>
                {section.type === "shopping_guide" ? (
                  <span className={styles.stepNumber} aria-hidden="true">{index + 1}</span>
                ) : (
                  <CheckCircle2 className={styles.stepCheck} aria-hidden="true" />
                )}
                <span>
                  <span className={styles.stepTitle}>{item.title}</span>
                  <span className={styles.stepText}>{item.description}</span>
                </span>
              </li>
            ))}
          </ol>
        )}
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
        relatedProducts={recommendations.slice(0, 6).map(clientProduct)}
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
      <MerchantStrip
        key={section.id}
        id={`${section.id}-title`}
        title={section.title}
        description={section.description}
        merchants={merchants.slice(0, 6)}
      />
    );
  }

  return (
    <section key={section.id} aria-labelledby={`${section.id}-title`} className={styles.section}>
      <h2 id={`${section.id}-title`} className={styles.title}>{section.title}</h2>
      {section.description && <p className={styles.description}>{section.description}</p>}
    </section>
  );
}

export default function ManagedHomepage({
  configuration,
  products,
  popularProducts,
  merchants,
  previewMode = false,
  stockedCategories,
}: Props) {
  const alreadyShown = new Set<string>();
  // Only the first product shelf is sent as finished cards; later ones are drawn on scroll.
  const shelves = { count: 0 };
  return (
    <main className={`${styles.page} container-page`}>
      {previewMode && (
        <div className={styles.previewBar} role="status">
          Pamje paraprake e draftit · Nuk është publikuar ende.
          <Link className={styles.previewLink} href="/admin/landing">Kthehu te redaktori</Link>
        </div>
      )}
      {configuration.sections.map((section) =>
        renderSection(section, products, popularProducts, merchants, previewMode, alreadyShown, stockedCategories, shelves))}
    </main>
  );
}
