import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { getProduct, getRelatedProducts } from "../../catalog";
import { formatPrice } from "../../format-price";
import ProductGallery from "../../product-gallery";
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
import { categoryHref, categoryPath, categorySegments } from "../../category-tree";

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
  const relatedProducts = previewMode ? [] : await getRelatedProducts(product);
  const productDetails = Object.entries(product.details ?? {});
  const sourceURL = product.sourceUrl?.startsWith("https://") ? product.sourceUrl : "";
  const categoryTrail = categorySegments(product.category);
  const minDeliveryDays = product.estimatedDeliveryMinBusinessDays;
  const maxDeliveryDays = product.estimatedDeliveryMaxBusinessDays;
  const deliveryEstimate = !previewMode &&
    typeof minDeliveryDays === "number" && Number.isInteger(minDeliveryDays) &&
    typeof maxDeliveryDays === "number" && Number.isInteger(maxDeliveryDays) &&
    minDeliveryDays >= 1 && maxDeliveryDays <= 60 && minDeliveryDays <= maxDeliveryDays
    ? { min: minDeliveryDays, max: maxDeliveryDays }
    : null;

  const discount = discountPercent(product);
  const priceReference = product.details?.["Çmimi referencë"];

  return (
    <main className="container-page space-y-10 pb-6 pt-4 sm:space-y-12 sm:pt-6">
      <div>
        <nav aria-label="Vendndodhja" className="mb-4 text-[13px] text-muted">
          <ol className="flex flex-wrap items-center gap-1">
            <li><Link href="/" className="hover:text-brand-700 hover:underline">Kryefaqja</Link></li>
            {categoryTrail.map((segment, index) => {
              const path = categoryPath(categoryTrail.slice(0, index + 1));
              return (
                <li className="flex items-center gap-1" key={path}>
                  <ChevronRight className="size-3.5" aria-hidden="true" />
                  <Link href={categoryHref(path)} className="hover:text-brand-700 hover:underline">{segment}</Link>
                </li>
              );
            })}
          </ol>
        </nav>
        {previewMode && (
          <Alert tone="warning" role="status" className="mb-4">
            <Info aria-hidden="true" />
            Ky është produkt shembull; katalogu real nuk është i disponueshëm tani.
          </Alert>
        )}

        <section className="grid gap-6 lg:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)] lg:gap-10" aria-labelledby="product-title">
          <div className="relative min-w-0">
            <ProductGallery product={product} />
            {discount > 0 && (
              <Badge tone="deal" className="absolute left-3 top-3 px-2 py-1 text-[13px] md:left-[96px]">-{discount}%</Badge>
            )}
          </div>

          <div className="min-w-0 space-y-5">
            <div className="space-y-2">
              <div className="flex flex-wrap items-center gap-2">
                {product.brandName && (
                  <Link
                    href={`/search?brand=${encodeURIComponent(product.brandName)}`}
                    className="text-[13px] font-semibold uppercase tracking-wide text-brand-700 hover:underline"
                  >
                    {product.brandName}
                  </Link>
                )}
                <Badge tone={product.merchantType === "OWN" ? "brand" : "neutral"}>
                  {product.merchantType === "OWN" ? "Nga ShopClass" : "Dyqan partner"}
                </Badge>
              </div>
              <h1 id="product-title" className="text-2xl font-bold leading-tight tracking-tight text-ink sm:text-[28px]">{product.name}</h1>
              <RatingSummary productId={product.id} />
            </div>

            <div className="rounded-lg border border-line bg-surface p-5 shadow-card">
              <ProductPriceLine product={product} size="lg" />
              <p className="mt-1 text-[13px] text-muted">
                Çmimi përfshin TVSH-në · Dërgesa llogaritet në shportë për çdo dyqan
              </p>
              {priceReference && (
                <p className="mt-2 rounded-md bg-canvas px-3 py-2 text-[12px] leading-snug text-muted">{priceReference}</p>
              )}
              <div className="mt-5">
                <ProductAvailability product={clientProduct(product)} previewMode={previewMode} />
              </div>
              <div className="mt-3 flex flex-wrap gap-2">
                <FavoriteButton product={clientProduct(product)} />
                <ShareProduct title={product.name} />
              </div>

              <ul className="mt-5 space-y-3 border-t border-line pt-5 text-[13.5px]">
                <li className="flex gap-3">
                  <Truck className="mt-0.5 size-5 shrink-0 text-brand-700" aria-hidden="true" />
                  <span>
                    <span className="block font-semibold text-ink">
                      {deliveryEstimate
                        ? `Dorëzimi për ${deliveryEstimate.min === deliveryEstimate.max ? deliveryEstimate.min : `${deliveryEstimate.min}–${deliveryEstimate.max}`} ditë pune`
                        : "Dërgesë me gjurmim"}
                    </span>
                    <span className="text-muted">
                      {deliveryEstimate ? "Vlerësim orientues i shitësit. " : ""}
                      {formatPrice(STANDARD_DELIVERY_FEE_MINOR, "EUR")} për dyqan, falas mbi {formatPrice(FREE_DELIVERY_THRESHOLD_MINOR, "EUR")} nga i njëjti dyqan.
                    </span>
                  </span>
                </li>
                <li className="flex gap-3">
                  <Banknote className="mt-0.5 size-5 shrink-0 text-brand-700" aria-hidden="true" />
                  <span>
                    <span className="block font-semibold text-ink">Paguaj në dorëzim ose me kartë</span>
                    <span className="text-muted">Pagesa me kartë kryhet në faqen e sigurt të Raiffeisen Bank.</span>
                  </span>
                </li>
                <li className="flex gap-3">
                  <RotateCcw className="mt-0.5 size-5 shrink-0 text-brand-700" aria-hidden="true" />
                  <span>
                    <span className="block font-semibold text-ink">Kthim i thjeshtë</span>
                    <span className="text-muted">Kërko kthimin nga faqja e porosisë në llogarinë tënde.</span>
                  </span>
                </li>
              </ul>
            </div>

            <div className="flex items-center gap-3 rounded-lg border border-line bg-surface p-4">
              <span className="grid size-11 shrink-0 place-items-center rounded-full bg-brand-50 text-brand-700">
                <Store className="size-5" aria-hidden="true" />
              </span>
              <div className="min-w-0 flex-1">
                <p className="text-[12.5px] text-muted">Shitet dhe dërgohet nga</p>
                <p className="flex items-center gap-1 truncate text-[15px] font-semibold text-ink">
                  {product.merchantName}
                  <BadgeCheck className="size-4 shrink-0 text-brand-600" aria-label="Dyqan i verifikuar" />
                </p>
              </div>
              {product.merchantType === "PARTNER" && product.merchantId ? (
                <Link className="shrink-0 text-[13.5px] font-semibold text-brand-700 hover:underline" href={`/merchants/${encodeURIComponent(product.merchantId)}`}>
                  Shiko dyqanin
                </Link>
              ) : (
                <Link className="shrink-0 text-[13.5px] font-semibold text-brand-700 hover:underline" href="/search?merchantType=OWN">
                  Më shumë
                </Link>
              )}
            </div>
          </div>
        </section>
      </div>

      <section className="grid items-start gap-6 lg:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)] lg:gap-10" aria-labelledby="product-facts-title">
        <div className="rounded-lg border border-line bg-surface p-5 sm:p-6">
          <h2 className="text-lg font-bold text-ink">Përshkrimi</h2>
          <p className="mt-3 whitespace-pre-line text-[15px] leading-relaxed text-ink-soft">
            {product.description || `Listim në kategorinë ${product.category}. Informacion shtesë nuk është dhënë nga katalogu.`}
          </p>
          {sourceURL && (
            <a className="mt-4 inline-flex items-center gap-1 text-[13.5px] font-semibold text-brand-700 hover:underline" href={sourceURL} target="_blank" rel="noreferrer">
              Burimi i të dhënave <ExternalLink className="size-3.5" aria-hidden="true" />
            </a>
          )}
        </div>
        <div className="rounded-lg border border-line bg-surface p-5 sm:p-6">
          <h2 id="product-facts-title" className="text-lg font-bold text-ink">Specifikimet</h2>
          <dl className="mt-3 divide-y divide-line text-[14px]">
            {product.brandName && <div className="grid grid-cols-[40%_1fr] gap-3 py-2.5"><dt className="text-muted">Marka</dt><dd className="font-medium text-ink">{product.brandName}</dd></div>}
            <div className="grid grid-cols-[40%_1fr] gap-3 py-2.5"><dt className="text-muted">Shitet nga</dt><dd className="font-medium text-ink">{product.merchantName}</dd></div>
            <div className="grid grid-cols-[40%_1fr] gap-3 py-2.5"><dt className="text-muted">Kategoria</dt><dd className="font-medium text-ink">{categoryTrail.join(" / ")}</dd></div>
            <div className="grid grid-cols-[40%_1fr] gap-3 py-2.5"><dt className="text-muted">Çmimi</dt><dd className="tabular font-medium text-ink">{formatPrice(product.priceMinor, product.currency)}</dd></div>
            {productDetails.filter(([label]) => label !== "Çmimi referencë").map(([label, value]) => (
              <div className="grid grid-cols-[40%_1fr] gap-3 py-2.5" key={label}><dt className="text-muted">{label}</dt><dd className="font-medium text-ink">{value}</dd></div>
            ))}
          </dl>
        </div>
      </section>

      <ProductReviews productId={product.id} />
      <ProductDiscovery currentProduct={clientProduct(product)} relatedProducts={relatedProducts.map(clientProduct)} />
    </main>
  );
}
