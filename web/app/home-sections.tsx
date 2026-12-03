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
    <section className="grid gap-3 sm:gap-4 lg:grid-cols-3" aria-labelledby={titleId}>
      <div className="relative overflow-hidden rounded-xl bg-brand-900 px-6 py-8 text-white sm:px-10 sm:py-12 lg:col-span-2">
        <div aria-hidden="true" className="pointer-events-none absolute -right-24 -top-24 size-80 rounded-full bg-brand-700/50" />
        <div aria-hidden="true" className="pointer-events-none absolute -bottom-32 right-24 size-72 rounded-full bg-brand-800" />
        <div className="relative max-w-xl">
          <p className="mb-3 inline-flex items-center gap-1.5 rounded-full bg-white/10 px-3 py-1 text-[12.5px] font-medium text-white/90">
            <Store className="size-3.5" aria-hidden="true" />
            ShopClass dhe dyqane partnere të verifikuara
          </p>
          <h1 id={titleId} className="text-[30px] font-extrabold leading-[1.1] tracking-tight sm:text-[42px]">
            {title}
          </h1>
          <p className="mt-3 max-w-md text-[15px] text-white/80 sm:text-base">
            {description}
          </p>
          <div className="mt-6 flex flex-wrap gap-3">
            <ButtonLink href={ctaHref} variant="cta" size="lg">
              {ctaLabel} <ArrowRight aria-hidden="true" />
            </ButtonLink>
            <ButtonLink href="/merchants" size="lg" className="border-white/30 bg-white/10 text-white hover:border-white/60 hover:bg-white/15">
              Shiko dyqanet
            </ButtonLink>
          </div>
          <ul className="mt-7 flex flex-wrap gap-x-5 gap-y-2 text-[13px] text-white/80">
            <li className="flex items-center gap-1.5"><Banknote className="size-4" aria-hidden="true" /> Paguaj në dorëzim</li>
            <li className="flex items-center gap-1.5"><CreditCard className="size-4" aria-hidden="true" /> Kartë me Raiffeisen</li>
            <li className="flex items-center gap-1.5"><RotateCcw className="size-4" aria-hidden="true" /> Kthime nga llogaria</li>
          </ul>
        </div>
      </div>
      <div className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-1" role="group" aria-label={previewMode ? "Produkte shembull" : "Produkte të veçuara"}>
        {featured.map((product) => (
          <Link
            key={product.id}
            href={`/products/${encodeURIComponent(product.id)}`}
            className="group flex flex-col overflow-hidden rounded-xl border border-line bg-surface hover:shadow-raised lg:flex-row lg:items-center"
          >
            <span className="relative block aspect-[4/3] shrink-0 lg:aspect-square lg:h-full lg:w-[45%]">
              <ProductArtwork product={clientProduct(product)} />
            </span>
            <span className="flex min-w-0 flex-col gap-1 p-3.5 sm:p-4">
              <span className="text-[12px] font-semibold uppercase tracking-wide text-brand-700">
                {previewMode ? "Shembull" : product.merchantType === "OWN" ? "Nga ShopClass" : "Dyqan partner"}
              </span>
              <span className="line-clamp-2 text-[14px] font-semibold leading-snug text-ink group-hover:text-brand-700">{product.name}</span>
              <ProductPriceLine product={product} />
              <span className="mt-1 hidden items-center gap-1 text-[13px] font-semibold text-brand-700 sm:flex">
                Shiko produktin <ChevronRight className="size-4" aria-hidden="true" />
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
    <section id={id === "categories-title" ? "kategorite" : undefined} aria-labelledby={id} className="scroll-mt-40">
      <SectionHeading
        id={id}
        title={title}
        description={description}
        action={<Link href="/search" className="flex items-center gap-1 text-[13.5px] font-semibold text-brand-700 hover:underline">Të gjitha <ChevronRight className="size-4" aria-hidden="true" /></Link>}
      />
      <nav aria-label="Kategoritë e produkteve">
        <ul className="grid grid-cols-4 gap-2 sm:gap-3 md:grid-cols-8">
          {departments.map((name) => {
            const Icon = departmentIcon(name.split(" > ")[0]);
            return (
              <li key={name}>
                <Link
                  href={categoryHref(name)}
                  title={name}
                  className="group flex h-full flex-col items-center gap-2 rounded-lg border border-line bg-surface px-1.5 py-3 text-center hover:border-brand-200 hover:bg-brand-50 sm:py-4"
                >
                  <span className="grid size-11 place-items-center rounded-full bg-brand-50 text-brand-700 group-hover:bg-white sm:size-12">
                    <Icon className="size-5 sm:size-6" aria-hidden="true" />
                  </span>
                  <span className="line-clamp-2 text-[12px] font-medium leading-tight text-ink sm:text-[13px]">{name.split(" > ").at(-1)}</span>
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
      className={tone === "deal" ? "rounded-xl border border-cta-600/15 bg-cta-50 p-4 sm:p-6" : undefined}
    >
      <SectionHeading
        id={`${id}-title`}
        title={title}
        description={description}
        action={
          actionLabel ? (
            <Link href={href} className="flex items-center gap-1 text-[13.5px] font-semibold text-brand-700 hover:underline">
              {actionLabel} <ChevronRight className="size-4" aria-hidden="true" />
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
        action={<Link href="/merchants" className="flex items-center gap-1 text-[13.5px] font-semibold text-brand-700 hover:underline">Të gjitha dyqanet <ChevronRight className="size-4" aria-hidden="true" /></Link>}
      />
      <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
        {merchants.map((merchant) => (
          <li key={merchant.id}>
            <Link
              href={`/search?merchantId=${encodeURIComponent(merchant.id)}`}
              className="flex h-full flex-col items-center gap-2 rounded-lg border border-line bg-surface p-4 text-center hover:border-brand-200 hover:shadow-raised"
              aria-label={`Shfleto produktet nga ${merchant.storeName}`}
            >
              <span className="relative size-14 overflow-hidden rounded-full border border-line bg-canvas">
                <MerchantAvatar name={merchant.storeName} imageUrl={merchant.profileImageUrl} decorative />
              </span>
              <span className="line-clamp-1 text-[14px] font-semibold text-ink">{merchant.storeName}</span>
              <span className="text-[12.5px] text-brand-700">Shiko produktet</span>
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
      className="flex flex-col items-start justify-between gap-5 rounded-xl border border-line bg-surface p-6 sm:flex-row sm:items-center sm:p-8"
    >
      <div className="flex gap-4">
        <span className="hidden size-12 shrink-0 place-items-center rounded-full bg-brand-50 text-brand-700 sm:grid">
          <Store className="size-6" aria-hidden="true" />
        </span>
        <div>
          <h2 id={id} className="text-lg font-bold text-ink sm:text-xl">{title}</h2>
          {description && <p className="mt-1 max-w-xl text-[14px] text-muted">{description}</p>}
        </div>
      </div>
      {ctaLabel && <ButtonLink href={ctaHref} variant="primary" size="lg">{ctaLabel}</ButtonLink>}
    </section>
  );
}
