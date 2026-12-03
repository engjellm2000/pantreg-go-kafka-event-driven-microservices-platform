import Link from "next/link";
import { cn } from "@/lib/cn";
import { Banknote, Heart, RotateCcw, ShieldCheck, Store, Truck, UserRound } from "@/components/icons";
import CartButton from "./cart-button";
import CategoryNavigation from "./category-navigation";
import MobileMenu from "./mobile-menu";
import SearchBox from "./search-box";
import { categoryHref, categoryTree } from "./category-tree";
import { STANDARD_DELIVERY_FEE_MINOR } from "./delivery";
import { formatPrice } from "./format-price";
import styles from "./site-header.module.css";

export function BrandLogo({ className = "" }: { className?: string }) {
  return (
    <Link
      href="/"
      className={cn(styles.logo, className)}
      aria-label="ShopClass, faqja kryesore"
    >
      <span className={styles.logoMark} aria-hidden="true">S</span>
      <span aria-hidden="true">Shop<span className={styles.logoAccent}>Class</span></span>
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
        className={`${styles.skipLink} sr-only`}
        href="#main-content"
      >
        Kalo te përmbajtja
      </a>
      <div className={styles.trustBar}>
        <ul className={`${styles.trustList} container-page`}>
          {trustItems.map(({ icon: Icon, label }) => (
            <li key={label} className={styles.trustItem}>
              <Icon className={styles.trustIcon} aria-hidden="true" />
              {label}
            </li>
          ))}
        </ul>
      </div>
      <header className={styles.header}>
        <div className={`${styles.headerRow} container-page`}>
          <MobileMenu />
          <BrandLogo />
          <div className={styles.searchDesktop}>
            <SearchBox />
          </div>
          <nav className={styles.actions} aria-label="Llogaria dhe shporta">
            <Link
              href="/account"
              className={styles.accountLink}
            >
              <UserRound className={styles.actionIcon} aria-hidden="true" />
              <span className={styles.accountText}>
                <span className={styles.accountGreeting}>Mirë se erdhe</span>
                <span className={styles.accountLabel}>Llogaria</span>
              </span>
              <span className={`${styles.accountShortLabel} sr-only`}>Llogaria</span>
            </Link>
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
            <CategoryNavigation />
            <ul className={styles.departments}>
              {categoryTree.slice(0, 6).map((department, index) => (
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
                Shit në ShopClass
              </Link>
            </div>
          </div>
        </div>
      </header>
    </>
  );
}
