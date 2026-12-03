import Link from "next/link";
import { Banknote, Heart, RotateCcw, ShieldCheck, Store, Truck, UserRound } from "@/components/icons";
import CartButton from "./cart-button";
import CategoryNavigation from "./category-navigation";
import MobileMenu from "./mobile-menu";
import SearchBox from "./search-box";
import { categoryHref, categoryTree } from "./category-tree";
import { STANDARD_DELIVERY_FEE_MINOR } from "./delivery";
import { formatPrice } from "./format-price";

export function BrandLogo({ className = "" }: { className?: string }) {
  return (
    <Link
      href="/"
      className={`inline-flex shrink-0 items-center gap-2 rounded-md text-[20px] font-extrabold tracking-tight text-brand-900 ${className}`}
      aria-label="ShopClass, faqja kryesore"
    >
      <span className="grid size-8 place-items-center rounded-md bg-brand-800 text-[15px] font-black text-white" aria-hidden="true">S</span>
      <span aria-hidden="true">Shop<span className="text-cta-600">Class</span></span>
    </Link>
  );
}

const trustItems = [
  { icon: Truck, label: `Dërgesë ${formatPrice(STANDARD_DELIVERY_FEE_MINOR, "EUR")} për çdo dyqan` },
  { icon: Banknote, label: "Paguaj në dorëzim ose me kartë" },
  { icon: RotateCcw, label: "Kthime direkt nga llogaria" },
  { icon: ShieldCheck, label: "Pagesë e sigurt me Raiffeisen" },
];

export default function SiteHeader() {
  return (
    <>
      <a
        className="sr-only z-[60] rounded-md bg-brand-800 px-4 py-2 font-semibold text-white focus:not-sr-only focus:fixed focus:left-3 focus:top-3"
        href="#main-content"
      >
        Kalo te përmbajtja
      </a>
      <div className="bg-brand-900 text-white">
        <ul className="container-page scrollbar-none flex h-9 items-center gap-6 overflow-x-auto text-[12.5px] font-medium text-white/90 lg:justify-center lg:gap-10">
          {trustItems.map(({ icon: Icon, label }) => (
            <li key={label} className="flex shrink-0 items-center gap-1.5">
              <Icon className="size-3.5 text-white/70" aria-hidden="true" />
              {label}
            </li>
          ))}
        </ul>
      </div>
      <header className="sticky top-0 z-40 border-b border-line bg-surface/95 backdrop-blur supports-[backdrop-filter]:bg-surface/85">
        <div className="container-page flex h-16 items-center gap-3 lg:h-[72px] lg:gap-6">
          <MobileMenu />
          <BrandLogo />
          <div className="hidden min-w-0 flex-1 md:block">
            <SearchBox />
          </div>
          <nav className="ml-auto flex items-center gap-0.5 md:ml-0" aria-label="Llogaria dhe shporta">
            <Link
              href="/account"
              className="flex h-11 items-center gap-2 rounded-md px-2.5 text-ink-soft hover:bg-canvas hover:text-ink"
            >
              <UserRound className="size-[22px]" aria-hidden="true" />
              <span className="hidden flex-col leading-tight xl:flex">
                <span className="text-[11.5px] text-muted">Mirë se erdhe</span>
                <span className="text-[13.5px] font-semibold text-ink">Llogaria</span>
              </span>
              <span className="sr-only xl:hidden">Llogaria</span>
            </Link>
            <Link
              href="/account#te-ruajtura"
              className="hidden h-11 items-center rounded-md px-2.5 text-ink-soft hover:bg-canvas hover:text-ink sm:flex"
              aria-label="Të ruajturat"
            >
              <Heart className="size-[22px]" aria-hidden="true" />
            </Link>
            <CartButton />
          </nav>
        </div>
        <div className="container-page pb-3 md:hidden">
          <SearchBox idSuffix="mobile" />
        </div>
        <div className="hidden border-t border-line lg:block">
          <div className="container-page flex h-11 items-center gap-1">
            <CategoryNavigation />
            <ul className="flex min-w-0 items-center overflow-hidden">
              {categoryTree.slice(0, 6).map((department, index) => (
                <li key={department.name} className={index >= 4 ? "hidden shrink-0 2xl:block" : "shrink-0"}>
                  <Link
                    href={categoryHref(department.name)}
                    className="block rounded-md px-3 py-2 text-[13.5px] font-medium text-ink-soft hover:bg-canvas hover:text-ink"
                  >
                    {department.name}
                  </Link>
                </li>
              ))}
            </ul>
            <div className="ml-auto flex shrink-0 items-center gap-1">
              <Link
                href="/merchants"
                className="rounded-md px-3 py-2 text-[13.5px] font-medium text-ink-soft hover:bg-canvas hover:text-ink"
              >
                Dyqanet
              </Link>
              <Link
                href="/orders/track"
                className="rounded-md px-3 py-2 text-[13.5px] font-medium text-ink-soft hover:bg-canvas hover:text-ink"
              >
                Gjurmo porosinë
              </Link>
              <Link
                href="/seller"
                className="flex items-center gap-1.5 rounded-md px-3 py-2 text-[13.5px] font-semibold text-brand-700 hover:bg-brand-50"
              >
                <Store className="size-4" aria-hidden="true" />
                Shit në ShopClass
              </Link>
            </div>
          </div>
        </div>
      </header>
    </>
  );
}
