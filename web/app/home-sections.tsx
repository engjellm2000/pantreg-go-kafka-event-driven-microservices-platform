import Link from "next/link";
import { ArrowRight, Banknote, ChevronRight, CreditCard, RotateCcw, Store } from "@/components/icons";
import { ButtonLink } from "@/components/ui/button";
import type { StoreProduct } from "./cart-provider";
import { categoryHref } from "./category-tree";
import { departmentIcon } from "./department-icons";
import HomeCarousel, { SectionHeading } from "./home-carousel";
import MerchantAvatar from "./merchant-avatar";
import type { MerchantProfile } from "./merchant-directory";
import ProductArtwork from "./product-artwork";
import { clientProduct } from "./client-product";
import ProductCard, { ProductPriceLine } from "./product-card";
import ProductDiscovery from "./product-discovery";
import styles from "./home-sections.module.css";

export function HomeHero({
  featured,
  previewMode,
  titleId = "home-title",
  title = "Gjithçka që të duhet, në një treg të besueshëm.",
  description = "Krahaso çmimet me TVSH të përfshirë, shih kush e shet produktin dhe porosit si mysafir ose me llogari.",
  ctaLabel = "Fillo blerjen",
  ctaHref = "/search",
}: {
  featured: StoreProduct[];
  previewMode: boolean;
  titleId?: string;
  title?: string;
  description?: string;
  ctaLabel?: string;
  ctaHref?: string;
}) {
  return (
    <section className={styles.hero} aria-labelledby={titleId}>
      <div className={styles.heroBanner}>
        <div aria-hidden="true" className={styles.glowTop} />
        <div aria-hidden="true" className={styles.glowBottom} />
        <div className={styles.heroContent}>
          <p className={styles.heroEyebrow}>
            <Store className={styles.heroEyebrowIcon} aria-hidden="true" />
            ShopClass dhe dyqane partnere të verifikuara
          </p>
          <h1 id={titleId} className={styles.heroTitle}>
            {title}
          </h1>
          <p className={styles.heroText}>
            {description}
          </p>
          <div className={styles.heroActions}>
            <ButtonLink href={ctaHref} variant="cta" size="lg">
              {ctaLabel} <ArrowRight aria-hidden="true" />
            </ButtonLink>
            <ButtonLink href="/merchants" size="lg" className={styles.heroSecondary}>
              Shiko dyqanet
            </ButtonLink>
          </div>
          <ul className={styles.heroPoints}>
            <li className={styles.heroPoint}><Banknote className={styles.icon} aria-hidden="true" /> Paguaj në dorëzim</li>
            <li className={styles.heroPoint}><CreditCard className={styles.icon} aria-hidden="true" /> Kartë me Raiffeisen</li>
            <li className={styles.heroPoint}><RotateCcw className={styles.icon} aria-hidden="true" /> Kthime nga llogaria</li>
          </ul>
        </div>
      </div>
      <div className={styles.featured} role="group" aria-label={previewMode ? "Produkte shembull" : "Produkte të veçuara"}>
        {featured.map((product) => (
          <Link
            key={product.id}
            href={`/products/${encodeURIComponent(product.id)}`}
            className={`${styles.featuredCard} group`}
          >
            <span className={styles.featuredImage}>
              <ProductArtwork product={clientProduct(product)} />
            </span>
            <span className={styles.featuredBody}>
              <span className={styles.featuredMerchant}>
                {previewMode ? "Shembull" : product.merchantType === "OWN" ? "Nga ShopClass" : "Dyqan partner"}
              </span>
              <span className={styles.featuredName}>{product.name}</span>
              <ProductPriceLine product={product} />
              <span className={styles.featuredMore}>
                Shiko produktin <ChevronRight className={styles.icon} aria-hidden="true" />
              </span>
            </span>
          </Link>
        ))}
      </div>
    </section>
  );
}

export function CategoryTiles({
  departments,
  id = "categories-title",
  title = "Bli sipas kategorisë",
  description,
}: {
  departments: string[];
  id?: string;
  title?: string;
  description?: string;
}) {
  return (
    <section id={id === "categories-title" ? "kategorite" : undefined} aria-labelledby={id} className={styles.categories}>
      <SectionHeading
        id={id}
        title={title}
        description={description}
        action={<Link href="/search" className={styles.seeAll}>Të gjitha <ChevronRight className={styles.icon} aria-hidden="true" /></Link>}
      />
      <nav aria-label="Kategoritë e produkteve">
        <ul className={styles.categoryGrid}>
          {departments.map((name) => {
            const Icon = departmentIcon(name.split(" > ")[0]);
            return (
              <li key={name}>
                <Link
                  href={categoryHref(name)}
                  title={name}
                  className={`${styles.categoryTile} group`}
                >
                  <span className={styles.categoryIcon}>
                    <Icon className={styles.categoryIconSvg} aria-hidden="true" />
                  </span>
                  <span className={styles.categoryName}>{name.split(" > ").at(-1)}</span>
                </Link>
              </li>
            );
          })}
        </ul>
      </nav>
    </section>
  );
}

export function ProductShelf({
  id,
  title,
  description,
  href,
  products,
  previewMode,
  tone,
  actionLabel = "Shiko të gjitha",
}: {
  id: string;
  title: string;
  description?: string;
  actionLabel?: string;
  href: string;
  products: StoreProduct[];
  previewMode: boolean;
  tone?: "deal";
}) {
  return (
    <section
      aria-labelledby={`${id}-title`}
      className={tone === "deal" ? styles.deals : undefined}
    >
      <SectionHeading
        id={`${id}-title`}
        title={title}
        description={description}
        action={
          actionLabel ? (
            <Link href={href} className={styles.seeAll}>
              {actionLabel} <ChevronRight className={styles.icon} aria-hidden="true" />
            </Link>
          ) : undefined
        }
      />
      <HomeCarousel id={id} label={title}>
        {products.map((product) => (
          <ProductCard key={product.id} product={product} previewMode={previewMode} />
        ))}
      </HomeCarousel>
    </section>
  );
}

export function HomeDiscovery({ previewMode }: { previewMode: boolean }) {
  return <ProductDiscovery previewMode={previewMode} />;
}

export function MerchantStrip({
  merchants,
  id = "seller-showcase-title",
  title = "Dyqanet në ShopClass",
  description = "Dyqane partnere të miratuara nga ekipi ynë.",
}: {
  merchants: MerchantProfile[];
  id?: string;
  title?: string;
  description?: string;
}) {
  return (
    <section aria-labelledby={id}>
      <SectionHeading
        id={id}
        title={title}
        description={description}
        action={<Link href="/merchants" className={styles.seeAll}>Të gjitha dyqanet <ChevronRight className={styles.icon} aria-hidden="true" /></Link>}
      />
      <ul className={styles.merchantGrid}>
        {merchants.map((merchant) => (
          <li key={merchant.id}>
            <Link
              href={`/search?merchantId=${encodeURIComponent(merchant.id)}`}
              className={styles.merchantCard}
              aria-label={`Shfleto produktet nga ${merchant.storeName}`}
            >
              <span className={styles.merchantAvatar}>
                <MerchantAvatar name={merchant.storeName} imageUrl={merchant.profileImageUrl} decorative />
              </span>
              <span className={styles.merchantName}>{merchant.storeName}</span>
              <span className={styles.merchantMore}>Shiko produktet</span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

export function SellerBanner({
  id = "partners-title",
  title = "Ke një dyqan? Shit në ShopClass.",
  description = "Apliko si shitës partner. Pas miratimit krijon listimet, menaxhon stokun dhe dërgon porositë nga paneli yt.",
  ctaLabel = "Apliko si shitës",
  ctaHref = "/seller",
}: {
  id?: string;
  title?: string;
  description?: string;
  ctaLabel?: string;
  ctaHref?: string;
}) {
  return (
    <section
      aria-labelledby={id}
      className={styles.sellerCta}
    >
      <div className={styles.sellerCtaBody}>
        <span className={styles.sellerCtaIcon}>
          <Store className={styles.sellerCtaIconSvg} aria-hidden="true" />
        </span>
        <div>
          <h2 id={id} className={styles.sellerCtaTitle}>{title}</h2>
          {description && <p className={styles.sellerCtaText}>{description}</p>}
        </div>
      </div>
      {ctaLabel && <ButtonLink href={ctaHref} variant="primary" size="lg">{ctaLabel}</ButtonLink>}
    </section>
  );
}
