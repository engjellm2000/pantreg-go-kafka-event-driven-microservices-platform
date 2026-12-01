import Link from "next/link";
import CartButton from "./cart-button";
import CategoryNavigation from "./category-navigation";
import SearchBox from "./search-box";

const navigation = [
  { href: "/#kategorite", label: "Kategoritë" },
  { href: "/search", label: "Produktet" },
  { href: "/merchants", label: "Shitësit" },
  { href: "/seller", label: "Për shitësit" },
];

export default function SiteHeader() {
  return (
    <>
      <a className="skip-link" href="#main-content">Kalo te përmbajtja</a>
      <div className="announcement">
        Dërgesa llogaritet në shportë <span aria-hidden="true">·</span> Zbulo ShopClass dhe partnerët
      </div>
      <header className="site-header">
        <Link className="brand" href="/" aria-label="ShopClass, faqja kryesore">
          <span className="brand-mark" aria-hidden="true">S</span>
          <span>ShopClass</span>
        </Link>
        <CategoryNavigation />
        <div className="header-actions">
          <SearchBox />
          <Link className="account-link" href="/account">Llogaria</Link>
          <CartButton />
          <details className="mobile-menu">
            <summary aria-label="Hap navigimin">Meny</summary>
            <nav aria-label="Navigimi për celular">
              {navigation.map((item) => (
                <Link href={item.href} key={item.href}>{item.label}</Link>
              ))}
              <Link href="/account">Llogaria</Link>
            </nav>
          </details>
        </div>
      </header>
    </>
  );
}
