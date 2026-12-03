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

type Props = {
  configuration: HomepageConfiguration;
  products: StoreProduct[];
  popularProducts: StoreProduct[];
  merchants: MerchantProfile[];
  previewMode?: boolean;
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
      />
    );
  }

  if (section.type === "category_campaigns" || section.type === "category_links") {
    if (section.categories.length === 0) return null;
    return (
      <CategoryTiles
        key={section.id}
        id={`${section.id}-title`}
        title={section.title}
        description={section.description || undefined}
        departments={section.categories}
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
      <section key={section.id} aria-labelledby={`${section.id}-title`} className="rounded-xl border border-line bg-surface p-6 sm:p-8">
        <SectionHeading
          id={`${section.id}-title`}
          title={section.title}
          description={section.description}
          action={section.type === "shopping_guide" && section.cta.label ? (
            <Link className="text-[13.5px] font-semibold text-brand-700 hover:underline" href={section.cta.href || "/orders/track"}>{section.cta.label}</Link>
          ) : undefined}
        />
        {items.length > 0 && (
          <ol className="mt-2 grid gap-5 sm:grid-cols-3">
            {items.map((item, index) => (
              <li key={`${section.id}-item-${index}`} className="flex gap-3">
                {section.type === "shopping_guide" ? (
                  <span className="grid size-8 shrink-0 place-items-center rounded-full bg-brand-50 text-[14px] font-bold text-brand-700" aria-hidden="true">{index + 1}</span>
                ) : (
                  <CheckCircle2 className="mt-0.5 size-5 shrink-0 text-success-600" aria-hidden="true" />
                )}
                <span>
                  <span className="block text-[14.5px] font-semibold text-ink">{item.title}</span>
                  <span className="block text-[13.5px] text-muted">{item.description}</span>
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
    <section key={section.id} aria-labelledby={`${section.id}-title`} className="rounded-xl border border-line bg-surface p-6 sm:p-8">
      <h2 id={`${section.id}-title`} className="text-xl font-bold text-ink">{section.title}</h2>
      {section.description && <p className="mt-1 max-w-2xl text-[14.5px] text-muted">{section.description}</p>}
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
    <main className="container-page space-y-10 pb-4 pt-4 sm:space-y-12 sm:pt-6">
      {previewMode && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-warning-600/25 bg-warning-50 px-4 py-3 text-[13.5px] font-medium text-warning-600" role="status">
          Pamje paraprake e draftit · Nuk është publikuar ende.
          <Link className="font-semibold underline" href="/admin/landing">Kthehu te redaktori</Link>
        </div>
      )}
      {configuration.sections.map((section) =>
        renderSection(section, products, popularProducts, merchants, previewMode, alreadyShown))}
    </main>
  );
}
