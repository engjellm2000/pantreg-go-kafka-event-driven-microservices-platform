import Link from "next/link";
import { ArrowRight, Banknote, ChevronRight, CreditCard, LayoutGrid, Package, RotateCcw, Search, ShieldCheck, Star, Store, TicketPercent } from "@/components/icons";
import { ButtonLink } from "@/components/ui/button";
import { loadCardPayments } from "./card-payments";
import type { StoreProduct } from "./cart-provider";
import { categoryHref } from "./category-tree";
import { departmentIcon } from "./department-icons";
import HomeCarousel, { SectionHeading } from "./home-carousel";
import MerchantAvatar from "./merchant-avatar";
import type { MerchantProfile } from "./merchant-directory";
import ProductArtwork from "./product-artwork";
import { clientProduct } from "./client-product";
import DeferredCarousel from "./deferred-carousel";
import HeroSlides from "./hero-slides";
import ProductCard, { discountPercent, ProductPriceLine } from "./product-card";
import ProductDiscovery from "./product-discovery";
import styles from "./home-sections.module.css";

export async function HomeHero({
  featured,
  previewMode,
  slides = [],
  titleId = "home-title",
  accent,
  title = "Gjithçka që të duhet, në një treg të besueshëm.",
  description = "Krahaso çmimet me TVSH të përfshirë, shih kush e shet produktin dhe porosit si mysafir ose me llogari.",
  ctaLabel = "Fillo blerjen",
  ctaHref = "/search",
}: {
  featured: StoreProduct[];
  previewMode: boolean;
  titleId?: string;
  /** Large gold first line of the heading, such as the slogan. */
  accent?: string;
  title?: string;
  description?: string;
  ctaLabel?: string;
  ctaHref?: string;
  /** Further banners that rotate after the first one. */
  slides?: HeroSlide[];
}) {
  // The card point appears only while card payment is live.
  const cardPayments = await loadCardPayments();
  const [spotlight, ...others] = featured;
  const mainSlide = (
        <div className={styles.heroGrid}>
        <div className={styles.heroContent}>
          <p className={styles.heroEyebrow}>
            <Store className={styles.heroEyebrowIcon} aria-hidden="true" />
            Pantreg dhe dyqane partnere të verifikuara
          </p>
          <h1 id={titleId} className={styles.heroTitle}>
            {accent && <span className={styles.heroAccent}>{accent}</span>}
            {accent ? <span className={styles.heroTitleRest}>{title}</span> : title}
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
            {cardPayments && <li className={styles.heroPoint}><CreditCard className={styles.icon} aria-hidden="true" /> Kartë me Raiffeisen</li>}
            <li className={styles.heroPoint}><RotateCcw className={styles.icon} aria-hidden="true" /> Kthime nga llogaria</li>
          </ul>
        </div>
        {spotlight && (
          <div className={styles.featured} role="group" aria-label={previewMode ? "Produkte shembull" : "Produkte të veçuara"}>
            {[spotlight, ...others.slice(0, 1)].map((product, index) => {
              const discount = previewMode ? 0 : discountPercent(product);
              return (
                <Link
                  key={product.id}
                  href={`/products/${encodeURIComponent(product.id)}`}
                  className={`${styles.featuredCard} ${index === 0 ? styles.featuredLead : styles.featuredSide} group`}
                >
                  <span className={styles.featuredImage}>
                    <ProductArtwork product={clientProduct(product)} large={index === 0} eager={index === 0} />
                    {discount > 0 && (
                      <span className={styles.featuredBurst}>
                        <span className="sr-only">Ulje </span>-{discount}%
                      </span>
                    )}
                  </span>
                  <span className={styles.featuredBody}>
                    <span className={styles.featuredMerchant}>
                      {previewMode ? "Shembull" : discount > 0 && index === 0 ? "Oferta e momentit" : product.merchantType === "OWN" ? "Nga Pantreg" : "Dyqan partner"}
                    </span>
                    <span className={styles.featuredName}>{product.name}</span>
                    <ProductPriceLine product={product} size={index === 0 ? "lg" : "md"} />
                    {index === 0 && (
                      <span className={styles.featuredMore}>
                        {discount > 0 ? "Rrembe ofertën" : "Shiko produktin"} <ArrowRight className={styles.icon} aria-hidden="true" />
                      </span>
                    )}
                  </span>
                </Link>
              );
            })}
          </div>
        )}
        </div>
  );
  return (
    <section className={styles.hero} aria-labelledby={titleId}>
      <div className={styles.heroBanner}>
        <div aria-hidden="true" className={styles.glowTop} />
        <div aria-hidden="true" className={styles.glowBottom} />
        <div aria-hidden="true" className={styles.heroStripes} />
        {slides.length > 0 ? (
          <HeroSlides labels={[accent ?? title, ...slides.map((slide) => slide.title)]}>
            {mainSlide}
            {slides.map((slide) => <PromoSlide key={slide.title} slide={slide} />)}
          </HeroSlides>
        ) : mainSlide}
      </div>
    </section>
  );
}

export type HeroSlide = {
  kicker: string;
  title: string;
  text: string;
  cta: { label: string; href: string };
  products: StoreProduct[];
};

function PromoSlide({ slide }: { slide: HeroSlide }) {
  return (
    <div className={styles.heroGrid}>
      <div className={styles.heroContent}>
        <p className={styles.slideKicker}>{slide.kicker}</p>
        <h2 className={styles.slideTitle}>{slide.title}</h2>
        <p className={styles.heroText}>{slide.text}</p>
        <div className={styles.heroActions}>
          <ButtonLink href={slide.cta.href} variant="cta" size="lg">
            {slide.cta.label} <ArrowRight aria-hidden="true" />
          </ButtonLink>
        </div>
      </div>
      <ul className={styles.collage} aria-label="Disa produkte">
        {slide.products.slice(0, 3).map((product) => (
          <li key={product.id}>
            <Link href={`/products/${encodeURIComponent(product.id)}`} className={styles.collageItem}>
              <span className={styles.collageImage}><ProductArtwork product={clientProduct(product)} /></span>
              <span className={styles.collageName}>{product.name}</span>
              <ProductPriceLine product={product} />
            </Link>
          </li>
        ))}
      </ul>
    </div>
  );
}

/** Real numbers from the catalog, so the claims stay true as it changes. */
export function HomeStats({
  products,
  moreProducts,
  stores,
  categories,
  bestDiscount,
}: {
  products: number;
  /** The catalog has more than the products counted. */
  moreProducts: boolean;
  stores: number;
  categories: number;
  bestDiscount: number;
}) {
  const stats = [
    bestDiscount > 0
      ? { value: `-${bestDiscount}%`, label: "ulja më e madhe tani", Icon: TicketPercent }
      : { value: `${products}${moreProducts ? "+" : ""}`, label: "produkte gati për porosi", Icon: Package },
    { value: String(stores), label: stores === 1 ? "dyqan i verifikuar" : "dyqane të verifikuara", Icon: ShieldCheck },
    { value: String(categories), label: "kategori produktesh", Icon: LayoutGrid },
    { value: "0 €", label: "parapagim, paguaj në dorëzim", Icon: Banknote },
  ];
  return (
    <section aria-label="Pantreg në shifra" className={`${styles.stats} ${styles.reveal}`}>
      <ul className={styles.statsList}>
        {stats.map(({ value, label, Icon }) => (
          <li key={label} className={styles.stat}>
            <Icon className={styles.statIcon} aria-hidden="true" />
            <span className={styles.statValue}>{value}</span>
            <span className={styles.statLabel}>{label}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}

const steps = [
  { title: "Gjeje", text: "Kërko ose shfleto sipas kategorisë. Kërkimi e kupton edhe kur shkruan gabim.", Icon: Search },
  { title: "Krahasoje", text: "Shih çmimin me TVSH, kush e shet dhe çfarë thonë blerësit me foto.", Icon: Star },
  { title: "Rrembeje", text: "Porosit si mysafir ose me llogari dhe paguaj kur të vjen pakoja.", Icon: Banknote },
];

export function HomeSteps() {
  return (
    <section aria-labelledby="home-steps-title" className={styles.reveal}>
      <SectionHeading id="home-steps-title" title="Si funksionon Pantreg" description="Tre hapa nga ideja te pakoja në derë." />
      <ol className={styles.stepList}>
        {steps.map(({ title, text, Icon }, index) => (
          <li key={title} className={styles.step}>
            <span className={styles.stepNumber} aria-hidden="true">0{index + 1}</span>
            <span className={styles.stepIcon}><Icon aria-hidden="true" /></span>
            <h3 className={styles.stepTitle}>{title}</h3>
            <p className={styles.stepText}>{text}</p>
          </li>
        ))}
      </ol>
    </section>
  );
}

export function HomeFinale() {
  return (
    <section aria-labelledby="home-finale-title" className={`${styles.finale} ${styles.reveal}`}>
      <div aria-hidden="true" className={styles.glowTop} />
      <div className={styles.finaleBody}>
        <p className={styles.finaleKicker}>Rrembe ofertën</p>
        <h2 id="home-finale-title" className={styles.finaleTitle}>Oferta e radhës po të pret.</h2>
        <p className={styles.finaleText}>Çdo ditë dyqanet shtojnë produkte dhe ulje të reja. Shiko ç&apos;ka në ofertë tani.</p>
        <div className={styles.heroActions}>
          <ButtonLink href="/search?onSale=1" variant="cta" size="lg">
            Shiko ofertat <ArrowRight aria-hidden="true" />
          </ButtonLink>
          <ButtonLink href="/search" size="lg" className={styles.heroSecondary}>Të gjitha produktet</ButtonLink>
        </div>
      </div>
      {/* eslint-disable-next-line @next/next/no-img-element -- static brand art, already sized */}
      <img src="/brand/pantreg-logo.webp" alt="" width={768} height={471} loading="lazy" decoding="async" className={styles.finaleLogo} />
    </section>
  );
}

export function CategoryTiles({
  departments,
  id = "categories-title",
  title = "Bli sipas kategorisë",
  description,
  pictures = {},
}: {
  departments: string[];
  id?: string;
  title?: string;
  description?: string;
  /** A product per category whose photo fills its bubble. */
  pictures?: Record<string, StoreProduct>;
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
          {departments.map((name, index) => {
            const Icon = departmentIcon(name.split(" > ")[0]);
            const picture = pictures[name];
            return (
              <li key={name}>
                <Link
                  href={categoryHref(name)}
                  title={name}
                  className={`${styles.categoryTile} group`}
                  data-tone={index % 5}
                >
                  <span className={`${styles.categoryIcon}${picture ? ` ${styles.categoryPhoto}` : ""}`}>
                    {picture
                      ? <ProductArtwork product={clientProduct(picture)} />
                      : <Icon className={styles.categoryIconSvg} aria-hidden="true" />}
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

export type PromoTile = { department: string; count: number; products: StoreProduct[] };

/** Big colored tiles for the busiest categories, each with a few photos. */
export function PromoTiles({ tiles }: { tiles: PromoTile[] }) {
  if (tiles.length === 0) return null;
  return (
    <section aria-label="Kategori në fokus" className={styles.reveal}>
      <ul className={styles.promoGrid}>
        {tiles.map(({ department, count, products }, index) => (
          <li key={department}>
            <Link href={categoryHref(department)} className={`${styles.promoTile} group`} data-tone={index % 3}>
              <span className={styles.promoText}>
                <span className={styles.promoKicker}>{count} produkte</span>
                <span className={styles.promoTitle}>{department.split(" > ").at(-1)}</span>
                <span className={styles.promoLine}>Çmime me TVSH, paguaj në dorëzim</span>
                <span className={styles.promoCta}>Bli tani <ArrowRight aria-hidden="true" /></span>
              </span>
              <span className={styles.promoPhotos} aria-hidden="true">
                {products.slice(0, 2).map((product) => (
                  <span key={product.id} className={styles.promoPhoto}><ProductArtwork product={clientProduct(product)} /></span>
                ))}
              </span>
            </Link>
          </li>
        ))}
      </ul>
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
  deferred = false,
}: {
  id: string;
  title: string;
  description?: string;
  actionLabel?: string;
  href: string;
  products: StoreProduct[];
  previewMode: boolean;
  tone?: "deal";
  /** Further down the page: cards are drawn when the shopper scrolls near. */
  deferred?: boolean;
}) {
  return (
    <section
      aria-labelledby={`${id}-title`}
      className={tone === "deal" ? styles.deals : undefined}
    >
      {tone === "deal" && <p className={styles.dealsKicker}><TicketPercent aria-hidden="true" /> Rrembe ofertën</p>}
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
      {deferred ? (
        <DeferredCarousel id={id} label={title} products={products.map(clientProduct)} previewMode={previewMode} />
      ) : (
        <HomeCarousel id={id} label={title}>
          {products.map((product) => (
            <ProductCard key={product.id} product={product} previewMode={previewMode} />
          ))}
        </HomeCarousel>
      )}
    </section>
  );
}

export function HomeDiscovery({ previewMode }: { previewMode: boolean }) {
  return <ProductDiscovery previewMode={previewMode} />;
}

export function MerchantStrip({
  merchants,
  id = "seller-showcase-title",
  title = "Dyqanet në Pantreg",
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
  title = "Ke një dyqan? Shit në Pantreg.",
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
