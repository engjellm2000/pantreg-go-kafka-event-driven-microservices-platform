import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { getProduct, getRelatedProducts } from "../../catalog";
import { formatPrice } from "../../format-price";
import ProductGallery from "../../product-gallery";
import ProductDiscovery from "../../product-discovery";
import ShareProduct from "../../share-product";
import FavoriteButton from "../../favorite-button";
import ProductIdentity from "../../product-identity";
import ProductPrice from "../../product-price";
import ProductReviews from "../../product-reviews";
import ProductAvailability from "../../product-availability";
import { categoryHref, categoryPath, categorySegments } from "../../category-tree";

type ProductPageProps = {
  params: Promise<{ id: string }>;
};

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

  return (
    <main className="product-detail-page">
      <nav className="breadcrumbs" aria-label="Vendndodhja">
        <Link href="/search">Produktet</Link>
        {categoryTrail.map((segment, index) => {
          const path = categoryPath(categoryTrail.slice(0, index + 1));
          return (
            <span className="breadcrumb-item" key={path}>
              <span aria-hidden="true">/</span>
              <Link href={categoryHref(path)}>{segment}</Link>
            </span>
          );
        })}
      </nav>
      {previewMode && <p className="preview-note" role="status">Ky është produkt shembull; katalogu real nuk është i disponueshëm tani.</p>}

      <section className="product-detail" aria-labelledby="product-title">
        <div className="product-detail-art">
          <ProductGallery product={product} />
          <span className={`merchant-badge ${product.merchantType === "OWN" ? "own" : ""}`}>
            {product.merchantType === "OWN" ? "ShopClass" : "Partner"}
          </span>
        </div>
        <div className="product-detail-copy">
          <h1 id="product-title">{product.name}</h1>
          <ProductIdentity product={product} />
          <div className="product-detail-price">
            <ProductPrice product={product} fullReference />
          </div>
          <p className="detail-description">
            {product.description || `Listim në kategorinë ${product.category}. Informacion shtesë nuk është dhënë nga katalogu.`}
          </p>
          <ProductAvailability product={product} previewMode={previewMode} />
          {deliveryEstimate && (
            <p className="detail-delivery-estimate">
              Vlerësim i shitësit:{" "}
              {deliveryEstimate.min === deliveryEstimate.max
                ? `${deliveryEstimate.min} ditë pune`
                : `${deliveryEstimate.min}–${deliveryEstimate.max} ditë pune`}
              . Afati është orientues.
            </p>
          )}
          <p className="detail-payment-note">
            Zgjedh mënyrën e pagesës gjatë përfundimit të porosisë.
          </p>
          <FavoriteButton product={product} />
          <ShareProduct title={product.name} />
        </div>
      </section>

      <section className="product-facts" aria-labelledby="product-facts-title">
        <h2 id="product-facts-title">Detajet e produktit</h2>
        <p className="product-facts-intro">
          Marka dhe shitësi shfaqen veçmas. Përshkrimi vjen nga katalogu; burimi i jashtëm lidhet kur është i disponueshëm.
        </p>
        <dl>
          {product.brandName && <div><dt>Marka</dt><dd>{product.brandName}</dd></div>}
          <div><dt>Shitet nga</dt><dd>{product.merchantName}</dd></div>
          <div><dt>Kategoria</dt><dd>{categoryTrail.join(" / ")}</dd></div>
          <div><dt>Çmimi</dt><dd>{formatPrice(product.priceMinor, product.currency)}</dd></div>
          {productDetails.map(([label, value]) => (
            <div key={label}><dt>{label}</dt><dd>{value}</dd></div>
          ))}
        </dl>
        <div className="product-facts-actions">
          {sourceURL && (
            <a className="text-button" href={sourceURL} target="_blank" rel="noreferrer">
              Shiko burimin e të dhënave ↗
            </a>
          )}
          <Link className="text-button" href="/search">← Kthehu te katalogu</Link>
        </div>
      </section>
      <ProductDiscovery currentProduct={product} relatedProducts={relatedProducts} />
      <ProductReviews productId={product.id} />
    </main>
  );
}
