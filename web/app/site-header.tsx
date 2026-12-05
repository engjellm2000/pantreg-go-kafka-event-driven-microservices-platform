import Link from "next/link";
import { cn } from "@/lib/cn";
import { Banknote, Heart, RotateCcw, ShieldCheck, Store, TicketPercent, Truck } from "@/components/icons";
import AccountMenu from "./account-menu";
import CartButton from "./cart-button";
import CategoryNavigation from "./category-navigation";
import MobileMenu from "./mobile-menu";
import SearchBox from "./search-box";
import { categoryHref } from "./category-tree";
import { loadCategoryTree, loadOfferCount } from "./stocked-categories";
import { loadCardPayments } from "./card-payments";
import { STANDARD_DELIVERY_FEE_MINOR } from "./delivery";
import { formatPrice } from "./format-price";
import styles from "./site-header.module.css";

/**
 * The Pantreg logo, linking home. The header uses the wordmark; the footer
 * the full logo with the cart and the "Rrembe ofertën" slogan. Both files
 * are already sized for 2x screens, so they skip the image optimizer.
 */
export function BrandLogo({ className = "", full = false }: { className?: string; full?: boolean }) {
  return (
    <Link href="/" className={cn(styles.logo, full && styles.logoFull, className)} aria-label="Pantreg, faqja kryesore">
      {/* eslint-disable-next-line @next/next/no-img-element -- a fixed-size brand image, already optimized */}
      <img
        src={full ? "/brand/pantreg-logo.webp" : "/brand/pantreg-wordmark.webp"}
        width={full ? 768 : 294}
        height={full ? 471 : 96}
        alt=""
        className={styles.logoImage}
        fetchPriority={full ? undefined : "high"}
        loading={full ? "lazy" : "eager"}
        decoding="async"
      />
    </Link>
  );
}

// Card payment is mentioned only while it is live (see card-payments.ts).
const trustItems = (cardPayments: boolean) => [
  { icon: Truck, label: `Dërgesë ${formatPrice(STANDARD_DELIVERY_FEE_MINOR, "EUR")} për çdo dyqan` },
  { icon: Banknote, label: cardPayments ? "Paguaj në dorëzim ose me kartë" : "Paguaj në dorëzim" },
  { icon: RotateCcw, label: "Kthime direkt nga llogaria" },
  cardPayments
    ? { icon: ShieldCheck, label: "Pagesë e sigurt me Raiffeisen" }
    : { icon: ShieldCheck, label: "Dyqane të verifikuara" },
];

export default async function SiteHeader() {
  const [tree, offerCount, cardPayments] = await Promise.all([loadCategoryTree(), loadOfferCount(), loadCardPayments()]);
  return (
    <>
      <a
        className={`${styles.skipLink} sr-only`}
        href="#main-content"
      >
        Kalo te përmbajtja
      </a>
      <div className={styles.trustBar}>
        <ul className={`${styles.trustList} container-page`}>
          {trustItems(cardPayments).map(({ icon: Icon, label }) => (
            <li key={label} className={styles.trustItem}>
              <Icon className={styles.trustIcon} aria-hidden="true" />
              {label}
            </li>
          ))}
        </ul>
      </div>
      <header className={styles.header}>
        <div className={`${styles.headerRow} container-page`}>
          <MobileMenu tree={tree} hasOffers={offerCount > 0} />
          <BrandLogo />
          <div className={styles.searchDesktop}>
            <SearchBox />
          </div>
          <nav className={styles.actions} aria-label="Llogaria dhe shporta">
            <AccountMenu />
            <Link
              href="/account#te-ruajtura"
              className={styles.favouritesLink}
              aria-label="Të ruajturat"
            >
              <Heart className={styles.actionIcon} aria-hidden="true" />
            </Link>
            <CartButton />
          </nav>
        </div>
        <div className={`${styles.searchMobile} container-page`}>
          <SearchBox idSuffix="mobile" />
        </div>
        <div className={styles.categoryBar}>
          <div className={`${styles.categoryRow} container-page`}>
            <CategoryNavigation tree={tree} />
            <ul className={styles.departments}>
              {offerCount > 0 && (
                <li className={styles.department}>
                  <Link href="/oferta" className={styles.offersLink}>
                    <TicketPercent className={styles.offersIcon} aria-hidden="true" />
                    Oferta
                  </Link>
                </li>
              )}
              {tree.slice(0, 6).map((department, index) => (
                <li key={department.name} className={index >= 4 ? styles.departmentWide : styles.department}>
                  <Link
                    href={categoryHref(department.name)}
                    className={styles.departmentLink}
                  >
                    {department.name}
                  </Link>
                </li>
              ))}
            </ul>
            <div className={styles.shortcuts}>
              <Link
                href="/merchants"
                className={styles.shortcutLink}
              >
                Dyqanet
              </Link>
              <Link
                href="/orders/track"
                className={styles.shortcutLink}
              >
                Gjurmo porosinë
              </Link>
              <Link
                href="/seller"
                className={styles.sellLink}
              >
                <Store className={styles.sellIcon} aria-hidden="true" />
                Shit në Pantreg
              </Link>
            </div>
          </div>
        </div>
      </header>
    </>
  );
}
