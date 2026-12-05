import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { getProduct, getRelatedProducts } from "../../catalog";
import { formatPrice } from "../../format-price";
import ProductGallery from "../../product-gallery";
import BuyerPhotos from "../../buyer-photos";
import ProductViewTracker from "../../product-view-tracker";
import BoughtTogether from "../../bought-together";
import ProductDiscovery from "../../product-discovery";
import ShareProduct from "../../share-product";
import { Banknote, BadgeCheck, ChevronRight, ExternalLink, Info, RotateCcw, Store, Truck } from "@/components/icons";
import { Alert, Badge } from "@/components/ui/primitives";
import FavoriteButton from "../../favorite-button";
import ProductReviews, { RatingSummary } from "../../product-reviews";
import { discountPercent, ProductPriceLine } from "../../product-card";
import { clientProduct } from "../../client-product";
import { FREE_DELIVERY_THRESHOLD_MINOR, STANDARD_DELIVERY_FEE_MINOR } from "../../delivery";
import ProductAvailability from "../../product-availability";
import ArrivalDate from "../../arrival-date";
import { deliveryDays } from "../../delivery-estimate";
import { loadCardPayments } from "../../card-payments";
import { jsonLd, loadAvailability, loadRating, productStructuredData, type Availability } from "../../product-structured-data";
import { publicBaseUrl } from "../../site-url";
import { categoryHref, categoryPath, categorySegments } from "../../category-tree";
import styles from "./page.module.css";

type ProductPageProps = {
  params: Promise<{ id: string }>;
};

// On-demand ISR: each product page renders on its first request and is then
// served from cache, regenerated in the background at most once a minute.
// The catalog data it reads is already cached for 60 s; stock, favourites and
// reviews load in the browser, so they stay live.
export const revalidate = 60;

export async function generateStaticParams() {
  return [];
}

export async function generateMetadata({ params }: ProductPageProps): Promise<Metadata> {
  const { id } = await params;
  const { product, previewMode } = await getProduct(id);
  if (!product) notFound();

  const canonical = `/products/${encodeURIComponent(product.id)}`;
  const description = previewMode
    ? `${product.brandName ? `${product.brandName} ` : ""}${product.name}, në kategorinë ${product.category}. Produkt shembull; katalogu real nuk është i disponueshëm tani.`
    : `${product.brandName ? `${product.brandName} · ` : ""}${product.name}, në kategorinë ${product.category}. Shitet nga ${product.merchantName}. Çmimi: ${formatPrice(product.priceMinor, product.currency)}.`;

  return {
    title: product.name,
    description,
    alternates: { canonical, languages: { sq: canonical } },
    openGraph: {
      title: product.name,
      description,
      type: "website",
      locale: "sq_AL",
    },
    ...(previewMode ? { robots: { index: false, follow: true } } : {}),
  };
}

export default async function ProductDetailPage({ params }: ProductPageProps) {
  const { id } = await params;
  const { product, previewMode } = await getProduct(id);
  if (!product) notFound();
  if (previewMode && process.env.NODE_ENV === "production") {
    // Keep serving the last good cached page while the catalog is down rather
    // than caching a sample product in its place.
    throw new Error("Catalog unavailable; keeping the cached product page.");
  }
  const [relatedProducts, cardPayments, availability, rating] = await Promise.all([
    previewMode ? Promise.resolve([]) : getRelatedProducts(product),
    loadCardPayments(),
    previewMode ? Promise.resolve<Availability>("unknown") : loadAvailability(product.id),
    previewMode ? Promise.resolve(null) : loadRating(product.id),
  ]);
  // Sample products shown while the catalogue is down are never described to search engines.
  const structuredData = previewMode ? null : productStructuredData(
    { ...product, sku: (product as { sku?: string }).sku },
    { baseUrl: publicBaseUrl(), availability, rating },
  );
  const productDetails = Object.entries(product.details ?? {});
  const sourceURL = product.sourceUrl?.startsWith("https://") ? product.sourceUrl : "";
  const categoryTrail = categorySegments(product.category);
  const delivery = deliveryDays(product);
  const sellerEstimate = product.estimatedDeliveryMaxBusinessDays != null &&
    delivery.max === product.estimatedDeliveryMaxBusinessDays;

  const discount = discountPercent(product);
  const priceReference = product.details?.["Çmimi referencë"];

  return (
    <main className={`${styles.page} container-page`}>
      {structuredData && (
        <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLd(structuredData) }} />
      )}
      <div>
        <nav aria-label="Vendndodhja" className={styles.breadcrumbs}>
          <ol className={styles.crumbs}>
            <li><Link href="/" className={styles.crumbLink}>Kryefaqja</Link></li>
            {categoryTrail.map((segment, index) => {
              const path = categoryPath(categoryTrail.slice(0, index + 1));
              return (
                <li className={styles.crumb} key={path}>
                  <ChevronRight className={styles.crumbIcon} aria-hidden="true" />
                  <Link href={categoryHref(path)} className={styles.crumbLink}>{segment}</Link>
                </li>
              );
            })}
          </ol>
        </nav>
        {previewMode && (
          <Alert tone="warning" role="status" className={styles.sampleNotice}>
            <Info aria-hidden="true" />
            Ky është produkt shembull; katalogu real nuk është i disponueshëm tani.
          </Alert>
        )}

        <section className={styles.overview} aria-labelledby="product-title">
          <div className={styles.galleryColumn}>
            <ProductGallery product={product} />
            {!previewMode && <BuyerPhotos productId={product.id} />}
            {!previewMode && <ProductViewTracker productId={product.id} />}
            {discount > 0 && (
              <Badge tone="deal" className={styles.discountBadge}>-{discount}%</Badge>
            )}
          </div>

          <div className={styles.summary}>
            <div className={styles.titleBlock}>
              <div className={styles.brandRow}>
                {product.brandName && (
                  <Link
                    href={`/search?brand=${encodeURIComponent(product.brandName)}`}
                    className={styles.brandLink}
                  >
                    {product.brandName}
                  </Link>
                )}
                <Badge tone={product.merchantType === "OWN" ? "brand" : "neutral"}>
                  {product.merchantType === "OWN" ? "Nga Pantreg" : "Dyqan partner"}
                </Badge>
              </div>
              <h1 id="product-title" className={styles.title}>{product.name}</h1>
              <RatingSummary productId={product.id} />
            </div>

            <div className={styles.priceCard}>
              <ProductPriceLine product={product} size="lg" />
              {discount > 0 && product.compareAtPriceMinor && (
                <p className={styles.saving}>
                  Kursen {formatPrice(product.compareAtPriceMinor - product.priceMinor, product.currency)} (−{discount}%) nga çmimi para ofertës
                </p>
              )}
              <p className={styles.vatNote}>
                Çmimi përfshin TVSH-në · Dërgesa llogaritet në shportë për çdo dyqan
              </p>
              {!previewMode && (
                <p className={styles.arrival}>
                  <Truck className={styles.arrivalIcon} aria-hidden="true" />
                  <span>Arrin <strong><ArrivalDate days={delivery} /></strong></span>
                </p>
              )}
              {priceReference && (
                <p className={styles.priceReference}>{priceReference}</p>
              )}
              <div className={styles.availability}>
                <ProductAvailability product={clientProduct(product)} previewMode={previewMode} />
              </div>
              <div className={styles.actions}>
                <FavoriteButton product={clientProduct(product)} />
                <ShareProduct title={product.name} />
              </div>

              <ul className={styles.perks}>
                <li className={styles.perk}>
                  <Truck className={styles.perkIcon} aria-hidden="true" />
                  <span>
                    <span className={styles.perkTitle}>Dërgesë me gjurmim</span>
                    <span className={styles.muted}>
                      {sellerEstimate ? "Data vjen nga vlerësimi i shitësit për porosi të bëra sot. " : "Data është orientuese, për porosi të bëra sot. "}
                      {formatPrice(STANDARD_DELIVERY_FEE_MINOR, "EUR")} për dyqan{FREE_DELIVERY_THRESHOLD_MINOR > 0 ? `, falas mbi ${formatPrice(FREE_DELIVERY_THRESHOLD_MINOR, "EUR")} nga i njëjti dyqan` : ""}.
                    </span>
                  </span>
                </li>
                <li className={styles.perk}>
                  <Banknote className={styles.perkIcon} aria-hidden="true" />
                  <span>
                    <span className={styles.perkTitle}>{cardPayments ? "Paguaj në dorëzim ose me kartë" : "Paguaj në dorëzim"}</span>
                    <span className={styles.muted}>{cardPayments
                      ? "Pagesa me kartë kryhet në faqen e sigurt të Raiffeisen Bank."
                      : "Paguan me para në dorë korrierit kur merr paketën."}</span>
                  </span>
                </li>
                <li className={styles.perk}>
                  <RotateCcw className={styles.perkIcon} aria-hidden="true" />
                  <span>
                    <span className={styles.perkTitle}>Kthim i thjeshtë</span>
                    <span className={styles.muted}>Kërko kthimin nga faqja e porosisë në llogarinë tënde.</span>
                  </span>
                </li>
              </ul>
            </div>

            <div className={styles.sellerCard}>
              <span className={styles.sellerIcon}>
                <Store className={styles.sellerIconSvg} aria-hidden="true" />
              </span>
              <div className={styles.sellerText}>
                <p className={styles.sellerLabel}>Shitet dhe dërgohet nga</p>
                <p className={styles.sellerName}>
                  {product.merchantName}
                  <BadgeCheck className={styles.verifiedIcon} aria-label="Dyqan i verifikuar" />
                </p>
              </div>
              {product.merchantType === "PARTNER" && product.merchantId ? (
                <Link className={styles.sellerLink} href={`/merchants/${encodeURIComponent(product.merchantId)}`}>
                  Shiko dyqanin
                </Link>
              ) : (
                <Link className={styles.sellerLink} href="/search?merchantType=OWN">
                  Më shumë
                </Link>
              )}
            </div>
          </div>
        </section>
      </div>

      <section className={styles.details} aria-labelledby="product-facts-title">
        <div className={styles.panel}>
          <h2 className={styles.panelTitle}>Përshkrimi</h2>
          <p className={styles.description}>
            {product.description || `Listim në kategorinë ${product.category}. Informacion shtesë nuk është dhënë nga katalogu.`}
          </p>
          {sourceURL && (
            <a className={styles.sourceLink} href={sourceURL} target="_blank" rel="noreferrer">
              Burimi i të dhënave <ExternalLink className={styles.crumbIcon} aria-hidden="true" />
            </a>
          )}
        </div>
        <div className={styles.panel}>
          <h2 id="product-facts-title" className={styles.panelTitle}>Specifikimet</h2>
          <dl className={styles.specs}>
            {product.brandName && <div className={styles.spec}><dt className={styles.muted}>Marka</dt><dd className={styles.specValue}>{product.brandName}</dd></div>}
            <div className={styles.spec}><dt className={styles.muted}>Shitet nga</dt><dd className={styles.specValue}>{product.merchantName}</dd></div>
            <div className={styles.spec}><dt className={styles.muted}>Kategoria</dt><dd className={styles.specValue}>{categoryTrail.join(" / ")}</dd></div>
            <div className={styles.spec}><dt className={styles.muted}>Çmimi</dt><dd className={styles.specPrice}>{formatPrice(product.priceMinor, product.currency)}</dd></div>
            {productDetails.filter(([label]) => label !== "Çmimi referencë").map(([label, value]) => (
              <div className={styles.spec} key={label}><dt className={styles.muted}>{label}</dt><dd className={styles.specValue}>{value}</dd></div>
            ))}
          </dl>
        </div>
      </section>

      {!previewMode && (
        <BoughtTogether idPrefix="product-bought-together" productIds={[product.id]}
          title="Blihen shpesh bashkë" description="Produkte që blerësit e këtij produkti porositën në të njëjtën porosi." />
      )}
      <ProductReviews productId={product.id} />
      <ProductDiscovery currentProduct={clientProduct(product)} relatedProducts={relatedProducts.map(clientProduct)} />
    </main>
  );
}
